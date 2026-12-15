package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/conf"
	"github.com/TypeTerrors/go_sync/internal/configfile"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/TypeTerrors/go_sync/internal/version"
	"github.com/charmbracelet/log"
	"github.com/mattn/go-isatty"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// A detached child logs startup errors privately. Return a distinct status
// so the parent can explain a profile conflict without parsing the host log.
const exitHostRunning = 73

func main() {
	if err := run(); err != nil && err != flag.ErrHelp {
		log.Error(err)
		if errors.Is(err, peerprofile.ErrHostRunning) {
			os.Exit(exitHostRunning)
		}
		os.Exit(1)
	}
}

func helpRequested(s string) bool {
	return s == "help" || s == "--help" || s == "-help" || s == "-h"
}

func run() error {
	if len(os.Args) == 1 && isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd()) {
		// Keep the legacy workspace command unless the user explicitly
		// chose a new terminal default in setup.
		if _, err := startupArgs(nil); errors.Is(err, configfile.ErrNoWorkspace) {
			return downloadsCommand(nil)
		}
		dir, err := peerprofile.Dir()
		if err != nil {
			return err
		}
		pin, err := peerprofile.Pinned(dir)
		if err != nil {
			return err
		}
		if pin.Launch != "" {
			return downloadsCommand(nil)
		}
	}
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version" || os.Args[1] == "version") {
		if len(os.Args) != 2 {
			return fmt.Errorf("version takes no additional arguments")
		}
		fmt.Println("GoSync " + version.Summary())
		return nil
	}
	if len(os.Args) > 1 && os.Args[1] == "config" {
		return runDaemon(os.Args[2:], true)
	}
	if len(os.Args) > 1 {
		if os.Args[1] == "--mode" || strings.HasPrefix(os.Args[1], "--mode=") {
			return launchMode(os.Args[1:])
		}
		switch os.Args[1] {
		case "--setup", "--yolo":
			return downloadsCommand(os.Args[1:])
		case "--service":
			return downloadsCommand(append([]string{"background"}, os.Args[2:]...))
		case "--tray":
			return launchMode(append([]string{"--mode=desktop"}, os.Args[2:]...))
		case "--status":
			return downloadsCommand(append([]string{"status"}, os.Args[2:]...))
		case "backup":
			return backupCommand(os.Args[2:])
		case "recover":
			return recoverCommand(os.Args[2:])
		case "peer":
			return peerArgs(os.Args[2:])
		case "destinations":
			return destinationsCommand(os.Args[2:])
		case "downloads":
			return downloadsCommand(os.Args[2:])
		case "session":
			return sessionCommand(os.Args[2:])
		case "tui":
			return tuiCommand(os.Args[2:])
		case "inspect", "verify", "history", "restore", "rescan":
			return maintenanceCommand(os.Args[1], os.Args[2:])
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "status" {
		return statusCommand(os.Args[2:])
	}
	if len(os.Args) > 1 && os.Args[1] == "init" {
		return initCommand(os.Args[2:])
	}
	if len(os.Args) > 1 && os.Args[1] == "trust" {
		return trustCommand(os.Args[2:])
	}
	if len(os.Args) > 1 && os.Args[1] == "prune" {
		return pruneCommand(os.Args[2:])
	}
	if len(os.Args) > 1 && (os.Args[1] == "complete" || os.Args[1] == "verify-complete") {
		return completionCommand(os.Args[1], os.Args[2:])
	}
	return runDaemon(os.Args[1:], false)
}

func runDaemon(arguments []string, describe bool) error {
	args, err := startupArgs(arguments)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("gosync", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "GoSync "+version.Summary())
		fmt.Fprint(flags.Output(), peerUsage)
		fmt.Fprintln(flags.Output())
		fmt.Fprintln(flags.Output(), "Setup: gosync init --sync-folder /path/to/shared\nStart: gosync (saved default config), or gosync --config FILE [options]\nCommands: peer, downloads, destinations, session, tui, init, config, trust, status, rescan, inspect, verify, history, restore, backup, recover, prune, complete, verify-complete\nUse gosync COMMAND --help for the selected tool.")
		fmt.Fprintln(flags.Output(), "Version: gosync --version")
		flags.PrintDefaults()
	}
	var configPath string
	flags.StringVar(&configPath, "config", "", "YAML or JSON configuration file; explicit flags override it")
	var cfg conf.Config
	var chunkKB int64
	var debug bool
	var sessionsOnly bool
	var deviceName string
	flags.BoolVar(&sessionsOnly, "sessions-only", false, "Run session-capable daemon without permanent folder synchronization")
	flags.StringVar(&deviceName, "device-name", "", "Friendly name advertised for transfer sessions")
	flags.StringVar(&cfg.ReceiveMode, "receive-mode", "automatic", "Incoming sessions: automatic, manual, or off")
	flags.StringVar(&cfg.ReceiveFolder, "receive-folder", "", "Automatic incoming folder (default: ~/GoSync Incoming; each session gets a separate subfolder)")
	flags.IntVar(&cfg.Transfers, "transfers", 2, "Maximum concurrent transfers per direction (1–64)")
	flags.Int64Var(&cfg.UploadLimit, "upload-limit", 0, "Aggregate outgoing file bytes/second (0 unlimited)")
	flags.Int64Var(&cfg.TransferQuantum, "transfer-quantum", 8<<20, "Payload bytes before yielding a delta transfer (0 unlimited)")
	flags.IntVar(&cfg.Fanout, "fanout", 2, "Preferred relay-tree fanout (0 for full mesh, 1–32)")
	flags.StringVar(&cfg.FolderID, "folder-id", "", "Shared folder identity (same on every authorized peer)")
	flags.StringVar(&cfg.SyncFolder, "sync-folder", "", "Folder to synchronize (required)")
	flags.StringVar(&cfg.Bootstrap, "bootstrap", "", "For existing files without history: seed or join")
	flags.StringVar(&cfg.StateDir, "state-dir", "./badgerdb-v2", "Persistent state outside the synchronized folder")
	flags.Int64Var(&chunkKB, "chunk-size", 64, "Transfer chunk size in KiB (1–1024)")
	flags.DurationVar(&cfg.SyncInterval, "sync-interval", time.Second, "Reconciliation and scan interval")
	flags.DurationVar(&cfg.RepairInterval, "repair-interval", time.Minute, "Maximum time before a full content verification")
	flags.StringVar(&cfg.Port, "port", "50051", "Listening port")
	flags.StringVar(&cfg.Peers, "peers", "", "Optional comma-separated peer host:port addresses")
	flags.BoolVar(&cfg.NoMDNS, "no-mdns", false, "Disable multicast discovery")
	flags.BoolVar(&cfg.NoDHT, "no-dht", false, "Disable DHT for magnet downloads")
	flags.BoolVar(&cfg.Insecure, "insecure", false, "Allow automatic LAN access without peer authentication or encryption")
	flags.StringVar(&cfg.TLSCert, "tls-cert", "", "PEM certificate for this peer")
	flags.StringVar(&cfg.TLSKey, "tls-key", "", "PEM private key for this peer")
	flags.StringVar(&cfg.TLSCA, "tls-ca", "", "PEM CA trusted for peer certificates")
	flags.BoolVar(&debug, "debug", false, "Enable debug logs")
	if err := parseConfigFlags(flags, args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if debug {
		log.SetLevel(log.DebugLevel)
	}
	if err = configfile.ValidateReceiveMode(cfg.ReceiveMode); err != nil {
		return err
	}
	cfg.ReceiveFolder, err = configfile.ReceiveFolder(cfg.ReceiveFolder)
	if err != nil {
		return err
	}
	if cfg.Fanout < 0 || cfg.Fanout > 32 {
		return fmt.Errorf("--fanout must be 0–32")
	}
	if cfg.SyncFolder == "" && !sessionsOnly {
		return fmt.Errorf("--sync-folder is required")
	}
	if chunkKB < 1 || chunkKB > 1024 {
		return fmt.Errorf("--chunk-size must be 1–1024 KiB")
	}
	cfg.ChunkSize = chunkKB * 1024
	if cfg.RepairInterval <= 0 {
		return fmt.Errorf("--repair-interval must be positive")
	}
	if cfg.SyncInterval <= 0 {
		return fmt.Errorf("--sync-interval must be positive")
	}
	port, err := servers.ParsePort(cfg.Port)
	if err != nil && !(sessionsOnly && cfg.Port == "0") {
		return err
	}
	serverCreds, clientCreds, err := transport(cfg)
	if err != nil {
		return err
	}
	for _, p := range strings.Split(cfg.Peers, ",") {
		if p != "" {
			if _, _, err = net.SplitHostPort(p); err != nil {
				return fmt.Errorf("invalid peer %q: %w", p, err)
			}
		}
	}
	var folder string
	if !sessionsOnly {
		folder, err = filepath.Abs(cfg.SyncFolder)
		if err != nil {
			return err
		}
		for _, private := range []string{configPath, cfg.StateDir, cfg.TLSKey} {
			if private == "" {
				continue
			}
			if err := outsideFolder(folder, private); err != nil {
				return err
			}
		}
	}
	if describe {
		if sessionsOnly {
			return fmt.Errorf("session-only configurations are controlled with gosync tui --state-dir; desktop Settings currently requires a permanent synchronization folder")
		}
		state, err := filepath.Abs(cfg.StateDir)
		if err != nil {
			return err
		}
		if configPath != "" {
			configPath, err = filepath.Abs(configPath)
			if err != nil {
				return err
			}
		}
		explicit := false
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "state-dir" {
				explicit = true
			}
		})
		return json.NewEncoder(os.Stdout).Encode(configfile.Description{
			ConfigPath: configPath, Folder: folder, StateDir: state, FolderID: cfg.FolderID,
			Insecure: cfg.Insecure, ExplicitState: explicit, Bootstrap: cfg.Bootstrap, SyncInterval: cfg.SyncInterval,
			ReceiveFolder: cfg.ReceiveFolder, ReceiveMode: cfg.ReceiveMode,
		})
	}
	if cfg.ReceiveMode == "automatic" && cfg.ReceiveFolder == "" {
		log.Warn("Automatic incoming transfers are unavailable: no home directory is configured; set --receive-folder explicitly. Permanent synchronization remains available.")
	}
	mode := folderHost
	if sessionsOnly {
		mode = sessionHost
	}
	return runHost(cfg, folder, port, serverCreds, clientCreds, mode, deviceName, nil)
}

func transport(cfg conf.Config) (credentials.TransportCredentials, credentials.TransportCredentials, error) {
	if cfg.Insecure {
		if cfg.TLSCert != "" || cfg.TLSKey != "" || cfg.TLSCA != "" {
			return nil, nil, fmt.Errorf("--insecure cannot be combined with TLS flags")
		}
		return insecure.NewCredentials(), insecure.NewCredentials(), nil
	}
	if cfg.TLSCert == "" || cfg.TLSKey == "" || cfg.TLSCA == "" {
		return nil, nil, fmt.Errorf("provide --tls-cert, --tls-key and --tls-ca, or use --insecure for automatic LAN access; for simple setup: gosync init --sync-folder /path/to/shared")
	}
	cert, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
	if err != nil {
		return nil, nil, err
	}
	pem, err := os.ReadFile(cfg.TLSCA)
	if err != nil {
		return nil, nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, nil, fmt.Errorf("invalid CA certificate")
	}
	server := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}
	// Certificates use a common service DNS SAN. Trust is restricted to the
	// explicitly configured private CA, not unauthenticated mDNS TXT records.
	client := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, RootCAs: pool, ServerName: "gosync"}
	return credentials.NewTLS(server), credentials.NewTLS(client), nil
}
