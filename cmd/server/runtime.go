package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/TypeTerrors/go_sync/conf"
	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/downloads"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/TypeTerrors/go_sync/internal/sessions"
	"github.com/TypeTerrors/go_sync/internal/version"
	pb "github.com/TypeTerrors/go_sync/proto"
	"github.com/charmbracelet/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// permanentJob owns only the existing folder's workers. Its engine/database
// remain open until host shutdown, preserving state ownership while stopped.
type permanentJob struct {
	mu          sync.Mutex
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	engine      *servers.Engine
	connections *servers.Connections
	discovery   func()
	host        context.Context
	cfg         conf.Config
	port        int
	credentials credentials.TransportCredentials
}

func (j *permanentJob) active() context.Context { j.mu.Lock(); defer j.mu.Unlock(); return j.ctx }
func (j *permanentJob) set(ctx context.Context, enabled bool) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.engine == nil {
		return fmt.Errorf("no permanent synchronization folder is configured")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if enabled {
		if j.ctx != nil {
			return nil
		}
		if err := j.host.Err(); err != nil {
			return err
		}
		jobCtx, cancel := context.WithCancel(j.host)
		connections := servers.NewConnections(jobCtx, j.engine, j.cfg.SyncInterval, grpc.WithTransportCredentials(j.credentials))
		connections.SetFanout(j.cfg.Fanout)
		var stop func()
		var err error
		if !j.cfg.NoMDNS {
			stop, err = servers.Discover(jobCtx, &j.wg, j.engine.ID(), j.port, connections)
			if err != nil {
				cancel()
				connections.Close()
				j.wg.Wait()
				return err
			}
		}
		j.ctx, j.cancel, j.connections, j.discovery = jobCtx, cancel, connections, stop
		for _, address := range strings.Split(j.cfg.Peers, ",") {
			if address != "" {
				connections.AddPeer(address)
			}
		}
		if err := j.engine.WriteStatus(connections.Status(), true); err != nil {
			cancel()
			if stop != nil {
				stop()
			}
			connections.Close()
			j.wg.Wait()
			j.ctx, j.cancel, j.connections, j.discovery = nil, nil, nil, nil
			return err
		}
		j.wg.Add(2)
		go func() { defer j.wg.Done(); j.engine.Watch(jobCtx, j.cfg.SyncInterval) }()
		go func() {
			defer j.wg.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-jobCtx.Done():
					return
				case <-ticker.C:
					if err := j.engine.WriteMetrics(); err != nil {
						log.Warnf("metrics: %v", err)
					}
					if err := j.engine.WriteStatus(connections.Status(), true); err != nil {
						log.Warnf("status: %v", err)
					}
				}
			}
		}()
		return nil
	}
	if j.ctx == nil {
		return nil
	}
	j.cancel()
	if j.discovery != nil {
		j.discovery()
	}
	j.connections.Close()
	j.wg.Wait()
	peers := j.connections.Status()
	j.ctx, j.cancel, j.connections, j.discovery = nil, nil, nil, nil
	if err := j.engine.WriteMetrics(); err != nil {
		return err
	}
	return j.engine.WriteStatus(peers, false)
}

type hostController struct {
	*sessions.Manager
	permanent *permanentJob
	downloads *downloads.Manager
	host      control.Activity
	lifetime  *peerprofile.Lifetime
	sendOnly  bool
}

func (h *hostController) AttachTerminal() (string, func(), error) {
	return h.lifetime.Attach()
}

func (h *hostController) StartService() error {
	if h.sendOnly {
		return errSendOnly
	}
	if h.host.Owner != "detached" {
		return fmt.Errorf("this peer is externally managed")
	}
	if h.downloads == nil {
		return fmt.Errorf("downloads are unavailable")
	}
	if err := h.downloads.StartService(); err != nil {
		return err
	}
	h.Manager.StartReceivers()
	return nil
}

func (h *hostController) Activity() control.Activity {
	a := h.host
	a.Role, a.Terminals = h.lifetime.Role(), h.lifetime.Terminals()
	a.CanSwitch = a.Owner == "detached" && h.downloads != nil
	s := h.Snapshot()
	if s.Receiving != nil {
		a.TransferMode = s.Receiving.Mode
	}
	a.Updated, a.PID, a.Permanent = s.Updated, s.PID, s.Permanent
	for _, item := range s.Sessions {
		a.Transfers = append(a.Transfers, control.Transfer{ID: item.ID, Label: item.Label, Role: item.Role, State: item.State})
		switch item.State {
		case "complete", "canceled":
		case "offered", "failed":
			a.PendingTransfers++
		default:
			a.ActiveTransfers++
		}
	}
	if h.downloads != nil {
		a.Downloads = h.downloads.Activity()
	}
	return a
}

func groupID(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum[:16]), nil
}

func (h *hostController) Snapshot() sessions.Snapshot {
	s := h.Manager.Snapshot()
	s.Permanent = &sessions.PermanentStatus{Configured: h.permanent.engine != nil, Running: h.permanent.active() != nil}
	return s
}

type hostMode int

const (
	folderHost hostMode = iota
	sessionHost
	downloadHost
)

func runHost(cfg conf.Config, folder string, port int, serverCreds, clientCreds credentials.TransportCredentials, mode hostMode, deviceName string, profile *downloadOptions) error {
	sessionsOnly := mode != folderHost
	if sessionsOnly && !control.Supported() {
		return fmt.Errorf("session-only mode currently requires macOS or Linux")
	}
	// Standalone downloads acquire this before initializing their identity.
	// Managed sync and session daemons must reserve the very same slot.
	if profile == nil && control.Supported() {
		host, err := reserveHost()
		if err != nil {
			return err
		}
		defer host.Close()
	}
	if err := os.MkdirAll(cfg.StateDir, 0700); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	state, err := filepath.Abs(cfg.StateDir)
	if err != nil {
		return err
	}
	group, err := groupID(cfg.TLSCA)
	if err != nil {
		return err
	}
	info := control.Activity{TransferFolder: cfg.ReceiveFolder, TransferMode: cfg.ReceiveMode, Owner: "daemon", Version: version.Summary(), Group: group, StateDir: state, Insecure: cfg.Insecure, LocalOnly: cfg.Insecure || cfg.LocalOnly, Fanout: cfg.Fanout, Discovery: !cfg.NoMDNS}
	lifetime := peerprofile.NewLifetime(profile != nil && profile.temporary, cancel)
	if profile != nil {
		profile.lifetime = lifetime
		info.Owner = profile.owner
	}
	automatic := mode == downloadHost && profile != nil && profile.lan != nil
	if automatic && !cfg.LocalOnly {
		info.LAN = profile.lan.Mode()
	}
	var endpoint *control.Endpoint
	if control.Supported() {
		endpoint, err = control.Listen(cfg.StateDir)
		if err != nil {
			return err
		}
		defer endpoint.Close()
	}
	budget, err := servers.NewTransferBudget(cfg.Transfers, cfg.UploadLimit, cfg.TransferQuantum)
	if err != nil {
		return err
	}
	job := &permanentJob{host: ctx, cfg: cfg, port: port, credentials: clientCreds}
	if !sessionsOnly {
		job.engine, err = servers.NewEngine(folder, cfg.StateDir, servers.WithFolderID(cfg.FolderID), servers.WithBootstrap(cfg.Bootstrap), servers.WithTransferBudget(budget))
		if err != nil {
			return err
		}
		defer job.engine.Close()
		job.engine.BlockSize, job.engine.RepairInterval = int(cfg.ChunkSize), cfg.RepairInterval
	}
	var listener net.Listener
	if automatic && profile.link != nil {
		info.LANInterface, info.LANAddress = profile.link.Name(), profile.link.Address()
		listener, err = profile.link.Listen(ctx, cfg.Port)
	} else {
		hostAddr := ""
		if cfg.LocalOnly {
			hostAddr = "127.0.0.1"
		}
		listener, err = net.Listen("tcp", net.JoinHostPort(hostAddr, cfg.Port))
	}
	if err != nil {
		return err
	}
	defer listener.Close()
	port = listener.Addr().(*net.TCPAddr).Port
	info.Port = port
	folderID := cfg.FolderID
	if job.engine != nil {
		folderID = job.engine.FolderID()
	}
	grpcServer := grpc.NewServer(append([]grpc.ServerOption{grpc.Creds(serverCreds), grpc.WaitForHandlers(true)}, servers.FolderServerOptions(folderID, job.active)...)...)
	defer grpcServer.Stop()
	if job.engine != nil {
		pb.RegisterFileSyncServiceServer(grpcServer, &servers.Service{Engine: job.engine, ChunkSize: int(cfg.ChunkSize)})
	}
	var manager *sessions.Manager
	var transfers *downloads.Manager
	if endpoint != nil {
		roots := []string{cfg.StateDir}
		if job.engine != nil {
			roots = append(roots, folder)
		}
		manager, err = sessions.New(ctx, sessions.Config{
			StateDir: filepath.Join(cfg.StateDir, "sessions"), Name: deviceName, Port: port,
			ReceiveFolder: cfg.ReceiveFolder, ReceiveMode: cfg.ReceiveMode, SuspendReceivers: lifetime.Temporary(),
			Interval: cfg.SyncInterval, DialOptions: []grpc.DialOption{grpc.WithTransportCredentials(clientCreds)},
			ReservedRoots: roots, Transfers: cfg.Transfers, UploadLimit: cfg.UploadLimit,
			TransferQuantum: cfg.TransferQuantum, BlockSize: int(cfg.ChunkSize), Insecure: cfg.Insecure, Budget: budget,
		})
		if err != nil {
			return err
		}
		defer manager.Close()
		if !cfg.LocalOnly && !automatic {
			manager.Register(grpcServer)
		}
		transfers, err = openDownloads(ctx, cfg, manager, roots, port, clientCreds, budget, mode, profile)
		if err != nil {
			if mode == downloadHost {
				return err
			}
			// A bad download record must not stop established folder
			// replication or prevent the session controller from starting.
			log.Errorf("Downloads unavailable: %v", err)
		} else {
			defer transfers.Close()
			if !cfg.Insecure && !cfg.LocalOnly {
				transfers.Register(grpcServer)
			}
		}
	}
	if profile != nil {
		if err = profile.saveNetwork(); err != nil {
			return err
		}
		if err = profile.saveOptions(); err != nil {
			return err
		}
	}
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		if err := grpcServer.Serve(listener); err != nil && ctx.Err() == nil {
			log.Error(err)
			cancel()
		}
	}()
	if job.engine != nil {
		if err := job.set(ctx, true); err != nil {
			cancel()
			grpcServer.Stop()
			<-serverDone
			return err
		}
	}
	var stopDiscovery func()
	var discoveryErr error
	if automatic && !cfg.NoMDNS {
		stopDiscovery, err = profile.lan.Start(ctx, port, func(cause error) {
			discoveryErr = fmt.Errorf("stopped private discovery on %q: %w", info.LANInterface, cause)
			cancel()
		})
		if err != nil {
			cancel()
			grpcServer.Stop()
			<-serverDone
			return err
		}
	} else if manager != nil && !cfg.NoMDNS {
		stopDiscovery, err = manager.Discover(ctx)
		if err != nil && mode == downloadHost {
			log.Warnf("LAN discovery unavailable, continuing locally and retrying: %v", err)
			stopDiscovery = retryDiscovery(ctx, manager)
		} else if err != nil {
			cancel()
			_ = job.set(context.Background(), false)
			grpcServer.Stop()
			<-serverDone
			return err
		}
	}
	var local *control.Server
	if manager != nil {
		var stop context.CancelFunc
		if mode == downloadHost && info.Owner != "service" {
			stop = cancel
		}
		var hosts []control.DownloadHost
		controller := &hostController{Manager: manager, permanent: job, downloads: transfers,
			host: info, lifetime: lifetime, sendOnly: profile != nil && profile.sendOnly}
		if transfers != nil {
			hosts = append(hosts, downloadController{transfers, stop, cfg.StateDir, controller})
		}
		lifetime.Arm()
		local = control.Serve(endpoint.Listener, controller, job.set, hosts...)
	}
	log.Infof("GoSync listening on port %d; permanent synchronization=%t", port, job.engine != nil)
	if job.engine != nil {
		log.Infof("permanent folder=%s node=%s", job.engine.FolderID(), job.engine.ID())
	}
	<-ctx.Done()
	if stopDiscovery != nil {
		stopDiscovery()
	}
	if local != nil {
		_ = local.Close()
	}
	grpcServer.Stop()
	<-serverDone
	if manager != nil {
		if err := manager.Close(); err != nil {
			log.Warnf("session shutdown: %v", err)
		}
	}
	if job.engine != nil {
		return job.set(context.Background(), false)
	}
	return discoveryErr
}
