package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/conf"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/downloads"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/TypeTerrors/go_sync/internal/sessions"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	"github.com/charmbracelet/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type downloadController struct {
	*downloads.Manager
	stop  context.CancelFunc
	state string
	host  *hostController
}

// An offline laptop can still open files and inspect downloads. Start
// advertising when an interface appears, under the host's normal lifetime.
func retryDiscovery(parent context.Context, host *sessions.Manager) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if stop, err := host.Discover(ctx); err == nil {
					log.Info("LAN discovery is available")
					<-ctx.Done()
					stop()
					return
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}

// Only a standalone downloads host accepts a local stop command. The
// permanent sync daemon stays under the control of its own supervisor.
func (d downloadController) Action(ctx context.Context, req dm.Request) (string, error) {
	if req.Action != "stop" && req.Action != "stop-for-switch" {
		return d.Manager.Action(ctx, req)
	}
	if d.stop == nil {
		return "", fmt.Errorf("this is a managed GoSync daemon")
	}
	if req.Action == "stop-for-switch" {
		if err := checkSwitch(d.host.Activity(), req); err != nil {
			return "", err
		}
	}
	if err := statefile.Write(filepath.Join(d.state, "stopped.json"), true); err != nil {
		return "", err
	}
	context.AfterFunc(ctx, d.stop)
	return "", nil
}

func openDownloads(ctx context.Context, cfg conf.Config, host *sessions.Manager, reserved []string, port int, creds credentials.TransportCredentials, budget *servers.TransferBudget, mode hostMode, profile *downloadOptions) (*downloads.Manager, error) {
	device := host.Snapshot().Device
	opts := downloads.Config{
		Private:  cfg.LocalOnly || cfg.Insecure,
		StateDir: filepath.Join(cfg.StateDir, "downloads"),
		Reserved: reserved,
		Device:   dm.Peer{ID: device.ID, Name: device.Name, Mode: "off", Online: true},
		Port:     port, Fanout: cfg.Fanout, Budget: budget, NoDHT: cfg.NoDHT,
	}
	if profile != nil {
		opts.Lifetime = profile.lifetime
		opts.ResetMode, opts.ResetFolder = profile.resetMode, profile.resetFolder
	}
	if cfg.ReceiveFolder != "" {
		opts.Folder = filepath.Join(cfg.ReceiveFolder, "Downloads")
	}
	if mode == downloadHost {
		if !opts.Lifetime.Temporary() {
			opts.Destinations, opts.Origins = os.Getenv("GOSYNC_DESTINATIONS"), os.Getenv("GOSYNC_ORIGINS")
		}
		opts.Folder = cfg.ReceiveFolder
		if profile != nil {
			opts.Folder = profile.folder
		}
		opts.Reserved = append(opts.Reserved, filepath.Dir(cfg.StateDir))
	}
	if !cfg.Insecure {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
		if err != nil {
			return nil, err
		}
		opts.Signer, _ = cert.PrivateKey.(*ecdsa.PrivateKey)
		sum := sha256.Sum256(cert.Certificate[0])
		opts.Device.ID = fmt.Sprintf("%x", sum[:16])
		if cfg.LocalOnly {
			return downloads.Open(ctx, opts)
		}
		if mode == downloadHost && profile != nil {
			opts.PriorJobs, err = profile.priorJobs()
			if err != nil {
				return nil, fmt.Errorf("check earlier downloads: %w", err)
			}
		}
		opts.Device.Mode = cfg.ReceiveMode
		opts.Dial = []grpc.DialOption{grpc.WithTransportCredentials(creds)}
		if profile != nil && profile.lan != nil {
			opts.LAN = profile.lan
			opts.Addresses = profile.lan.Addresses
			opts.Dial = append(opts.Dial, grpc.WithNoProxy())
			if profile.link != nil {
				opts.Dial = append(opts.Dial, grpc.WithContextDialer(profile.link.DialContext))
			}
			return downloads.Open(ctx, opts)
		}
		opts.SessionPeer = host.ObservePeer
		opts.Addresses = func() []string {
			addrs := host.PeerAddresses()
			if cfg.Peers != "" {
				addrs = append(addrs, strings.Split(cfg.Peers, ",")...)
			}
			return addrs
		}
	}
	return downloads.Open(ctx, opts)
}
