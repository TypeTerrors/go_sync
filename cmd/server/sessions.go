package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/sessions"
	"github.com/TypeTerrors/go_sync/internal/tui"
)

type peerFlags []string

func (p *peerFlags) String() string         { return strings.Join(*p, ",") }
func (p *peerFlags) Set(value string) error { *p = append(*p, value); return nil }

func controlState(state, config string) (string, error) {
	if state != "" && config != "" {
		return "", fmt.Errorf("choose one of --state-dir or --config")
	}
	if !control.Supported() {
		return "", fmt.Errorf("transfer-session controls currently require macOS or Linux")
	}
	if state != "" {
		return filepath.Abs(state)
	}
	if config == "" {
		dir, err := peerprofile.Dir()
		if err != nil {
			return "", err
		}
		s, err := peerprofile.Resolve(dir)
		if err != nil {
			return "", err
		}
		if s.Profile != "" {
			return filepath.Join(s.Profile, "state"), nil
		}
		config = s.Config
	}
	config, err := filepath.Abs(config)
	if err != nil {
		return "", err
	}
	values, err := readConfigValues(config)
	if err != nil {
		return "", err
	}
	state = values["state-dir"]
	if state == "" {
		return "", fmt.Errorf("configuration needs an explicit state-dir for local control")
	}
	if !filepath.IsAbs(state) {
		state = filepath.Join(filepath.Dir(config), state)
	}
	return filepath.Abs(state)
}

const sessionUsage = `gosync session list                     Show this host and its folder transfers
gosync session peers                    List folder peer IDs and receiving policies
gosync session add-peer HOST:PORT       Connect to a known peer by address
gosync session create --source DIR --peer ID [--peer ID ...] [--label NAME]
gosync session inspect ID               Read a session and its participants
gosync session accept ID --destination DIR
gosync session finish|cancel|resume ID
gosync session permanent-start|permanent-stop

Use a running peer. Append --state-dir DIR or --config FILE to select one.
Use the ID from session peers for --peer, or supply HOST:PORT.
Other options: --json, --timeout 30s. For the folder interface use gosync tui.
`

func sessionCommand(args []string) error {
	if len(args) == 1 && helpRequested(args[0]) {
		fmt.Print(sessionUsage)
		return nil
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: gosync session list|peers|create|accept|inspect|finish|cancel|resume|add-peer|permanent-start|permanent-stop [options]")
	}
	action, args := args[0], args[1:]
	var id string
	switch action {
	case "accept", "inspect", "finish", "cancel", "resume", "add-peer":
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("session %s requires an ID (or address for add-peer) before flags", action)
		}
		id, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("session "+action, flag.ContinueOnError)
	state := flags.String("state-dir", "", "Existing daemon state directory")
	config := flags.String("config", "", "Existing daemon configuration")
	folder := flags.String("source", "", "Source folder to watch, including existing contents")
	destination := flags.String("destination", "", "Empty local destination folder for accepting an offer")
	label := flags.String("label", "", "Optional transfer session label")
	jsonOutput := flags.Bool("json", false, "Print machine-readable JSON")
	wait := flags.Duration("timeout", 30*time.Second, "Local control request timeout")
	var peers peerFlags
	flags.Var(&peers, "peer", "Selected discovered peer ID or host:port (repeatable)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected session arguments")
	}
	resolved, err := controlState(*state, *config)
	if err != nil {
		return err
	}
	client := control.NewClient(control.SocketPath(resolved))
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), *wait)
	defer cancel()
	var result any
	switch action {
	case "list":
		result, err = client.Snapshot(ctx)
	case "peers":
		var snapshot sessions.Snapshot
		snapshot, err = client.Snapshot(ctx)
		result = snapshot.Peers
	case "inspect":
		var snapshot sessions.Snapshot
		snapshot, err = client.Snapshot(ctx)
		if err == nil {
			err = fmt.Errorf("unknown session %s", id)
			for _, item := range snapshot.Sessions {
				if item.ID == id {
					result, err = item, nil
					break
				}
			}
		}
	case "add-peer":
		result, err = client.AddPeer(ctx, id)
	case "create":
		if *folder == "" || len(peers) == 0 {
			return fmt.Errorf("session create requires --source DIRECTORY and at least one --peer")
		}
		var selected []string
		for _, peer := range peers {
			if strings.Contains(peer, ":") {
				var found sessions.Peer
				found, err = client.AddPeer(ctx, peer)
				if err != nil {
					return err
				}
				peer = found.ID
			}
			selected = append(selected, peer)
		}
		root, pathErr := filepath.Abs(*folder)
		if pathErr != nil {
			return pathErr
		}
		result, err = client.Create(ctx, sessions.CreateRequest{Folder: root, Label: *label, Peers: selected})
	case "accept":
		if *destination == "" {
			return fmt.Errorf("session accept requires --destination DIRECTORY")
		}
		root, pathErr := filepath.Abs(*destination)
		if pathErr != nil {
			return pathErr
		}
		result, err = client.Accept(ctx, id, root)
	case "finish":
		err = client.Finish(ctx, id)
	case "cancel":
		err = client.Cancel(ctx, id)
	case "resume":
		err = client.Resume(ctx, id)
	case "permanent-start":
		err = client.Permanent(ctx, true)
	case "permanent-stop":
		err = client.Permanent(ctx, false)
	default:
		return fmt.Errorf("unknown session command %q", action)
	}
	if err != nil {
		return err
	}
	if result == nil {
		result = map[string]any{"ok": true, "action": action, "id": id}
	}
	encoder := json.NewEncoder(os.Stdout)
	if !*jsonOutput {
		encoder.SetIndent("", "  ")
	}
	return encoder.Encode(result)
}

func tuiCommand(args []string) error {
	flags := flag.NewFlagSet("tui", flag.ContinueOnError)
	state := flags.String("state-dir", "", "Existing daemon state directory")
	config := flags.String("config", "", "Existing daemon configuration")
	newSession := flags.Bool("new", false, "Open the new folder transfer wizard")
	id := flags.String("session", "", "Open an existing transfer session")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected terminal interface arguments")
	}
	if *newSession && *id != "" {
		return fmt.Errorf("choose one of --new or --session")
	}
	resolved, err := controlState(*state, *config)
	if err != nil {
		return err
	}
	client := control.NewClient(control.SocketPath(resolved))
	defer client.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := tui.CheckTerminal(); err != nil {
		return err
	}
	dir, err := peerprofile.Dir()
	if err != nil {
		dir = resolved
	}
	catalogPath := filepath.Join(dir, "cascade")
	if _, err = os.Stat(filepath.Join(filepath.Dir(resolved), "group", "identity", "peer.pem")); err == nil {
		catalogPath = filepath.Dir(resolved)
	}
	settings, loadErr := catalog.Load(catalogPath)
	err = cascade.RunFolders(ctx, client, settings, loadErr, tui.Options{StartAtNew: *newSession, SessionID: *id})
	return terminalExit(ctx, err)
}
