//go:build desktop && (linux || darwin)

package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/TypeTerrors/go_sync/internal/configfile"
	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/desktop/status"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/ncruces/zenity"
)

func (a *App) selectInitialPeer(ctx context.Context) error {
	// Desktop autostart controls only the icon. Observe the selected profile
	// without starting a detached peer or racing the login service. A later
	// click on Start can still run setup if no profile has been selected.
	login := len(a.initial) == 1 && a.initial[0] == "--login"
	setup := len(a.initial) == 1 && a.initial[0] == "--setup"
	// Keep --setup for a manual retry. Canceling the wizard must never
	// turn Start into an implicit first launch on Open LAN.
	if login {
		a.initial = nil
	} else if !setup && len(a.initial) > 0 {
		flag, path := a.initial[0], a.initial[1]
		switch flag {
		case "--profile":
			return a.attachPeer(ctx, path, false)
		case "--state-dir":
			a.selectHost(path, configfile.Description{StateDir: path, ExplicitState: true})
			return nil
		case "--config":
			return a.selectConfig(ctx, path)
		}
	}
	choices, err := peerprofile.Choices(a.store.Dir)
	if err != nil {
		return err
	}
	if login && len(choices) != 1 {
		return nil
	}
	if len(choices) == 0 {
		if setup {
			return a.newPeer(ctx)
		}
		return a.attachPeer(ctx, filepath.Join(a.store.Dir, "cascade"), false)
	}
	selected := choices[0]
	if len(choices) > 1 {
		var labels []string
		for _, item := range choices {
			labels = append(labels, item.Path())
		}
		i, err := a.choose("Choose profile", "Choose the profile for this device. Work on other profiles stays active.", labels)
		if err != nil {
			return err
		}
		selected = choices[i]
		if err = peerprofile.Save(a.store.Dir, selected); err != nil {
			return err
		}
	}
	if selected.Profile != "" {
		if login {
			return a.selectStoppedPeer(selected.Profile, profileDescription(selected.Profile))
		}
		return a.attachPeer(ctx, selected.Profile, false)
	}
	return a.selectConfig(ctx, selected.Config)
}

// Never install or wake a permanent folder just because the tray opened.
func (a *App) selectConfig(ctx context.Context, path string) error {
	ctx, cancel := commandContext(ctx)
	defer cancel()
	cfg, err := a.client.Resolve(ctx, path)
	if err == nil {
		a.selectHost(path, cfg)
	}
	return err
}

func (a *App) newPeer(ctx context.Context) error {
	options := []string{"Use this computer only", "Create a group", "Join a group", "Set up folder sync", "Use existing configuration"}
	choice, err := zenity.List("Choose how this device receives downloads. Folder sync is optional.", options, a.options("This device")...)
	if err != nil {
		return err
	}
	profile := filepath.Join(a.store.Dir, "cascade")
	var extras []string
	switch choice {
	case options[0]:
		extras = []string{"--local-only"}
	case options[1]:
		extras = []string{"--invite-only"}
	case options[2]:
		dir, err := zenity.SelectFile(append(a.options("Select private invitation directory"), zenity.Directory())...)
		if err != nil {
			return err
		}
		join, cancel := commandContext(ctx)
		_, err = a.client.Run.Run(join, a.client.Binary, "downloads", "join", "--profile", profile, "--identity", dir)
		cancel()
		if err != nil {
			return err
		}
	case options[3]:
		return a.openWindow("settings")
	case options[4]:
		path, err := zenity.SelectFile(append(a.options("Choose existing configuration"), zenity.FileFilters{{Name: "GoSync configuration", Patterns: []string{"*.yaml", "*.yml", "*.json"}}})...)
		if err != nil {
			return err
		}
		if err = a.selectExisting(ctx, path); err != nil {
			return err
		}
		return a.openWindow("settings")
	default:
		return zenity.ErrCanceled
	}
	if err = a.attachPeer(ctx, profile, true, extras...); err != nil {
		return err
	}
	return peerprofile.Save(a.store.Dir, peerprofile.Selection{Profile: profile})
}

func (a *App) selectHost(path string, cfg configfile.Description) {
	a.mu.Lock()
	a.path, a.cfg, a.problem = path, cfg, ""
	a.mu.Unlock()
}

func profileDescription(path string) configfile.Description {
	return configfile.Description{Profile: path, StateDir: filepath.Join(path, "state"), ExplicitState: true}
}

// Delegate the startup lock and profile checks to exactly the same CLI as a
// terminal launch. A deliberate stop is a normal idle state for the tray.
func (a *App) attachPeer(ctx context.Context, path string, explicit bool, extra ...string) error {
	ctx, cancel := commandContext(ctx)
	defer cancel()
	cfg := profileDescription(path)
	args := []string{"peer", "attach"}
	if explicit {
		args = []string{"--mode=background"}
	}
	args = append(args, "--profile", path)
	out, err := a.client.Run.Run(ctx, a.client.Binary, append(args, extra...)...)
	if err != nil && !explicit {
		if _, stopErr := os.Stat(filepath.Join(cfg.StateDir, "stopped.json")); stopErr == nil {
			return a.selectStoppedPeer(path, cfg)
		}
		if owner, ownerErr := a.native.ManagedPath(); ownerErr == nil && owner == path {
			return a.selectStoppedPeer(path, cfg)
		}
	}
	if err != nil {
		return err
	}
	var peer control.Activity
	if err = json.Unmarshal([]byte(out), &peer); err != nil {
		return err
	}
	if peer.PID <= 0 || control.SocketPath(peer.StateDir) != control.SocketPath(cfg.StateDir) {
		return errors.New("the host returned a different profile")
	}
	cfg.FolderID = peer.Group
	applyTransferSettings(&cfg, peer)
	a.selectHost(path, cfg)
	return nil
}

// Download destinations can be changed while a peer runs. Incoming folder
// transfers use a separate inbox and retain their own approval policy.
func applyTransferSettings(cfg *configfile.Description, p control.Activity) {
	cfg.ReceiveMode, cfg.ReceiveFolder = p.TransferMode, p.TransferFolder
}

func (a *App) selectStoppedPeer(path string, cfg configfile.Description) error {
	saved := map[string]string{}
	b, err := os.ReadFile(filepath.Join(cfg.Profile, "host-options.json"))
	if err == nil {
		if err = json.Unmarshal(b, &saved); err != nil {
			return fmt.Errorf("read peer settings: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	cfg.ReceiveFolder = saved["incoming-folder"]
	if cfg.ReceiveFolder == "" {
		cfg.ReceiveFolder = saved["folder"]
	}
	if cfg.ReceiveFolder == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		cfg.ReceiveFolder = filepath.Join(home, "Downloads", "GoSync")
	}
	cfg.ReceiveMode = saved["receive-mode"]
	if cfg.ReceiveMode == "" {
		cfg.ReceiveMode = "automatic"
	}
	if saved["local-only"] == "true" {
		cfg.ReceiveMode = "off"
	}
	a.selectHost(path, cfg)
	return nil
}

func canRescan(m status.Model, cfg configfile.Description) bool {
	return m.Fresh && cfg.Folder != "" && (m.Peer == nil || m.Peer.Permanent != nil && m.Peer.Permanent.Running)
}

func stopWarning(p control.Activity) string {
	text := "Downloads, mirroring and folder transfers on this device will stop."
	if p.PID > 0 {
		text += fmt.Sprintf("\n\n%s · PID %d\n%d downloading · %d mirroring · %d active folder transfers", p.Downloads.Device.Name, p.PID, p.Downloads.Active, p.Downloads.Mirroring, p.ActiveTransfers)
		if p.Permanent != nil && p.Permanent.Running {
			text += "\nPermanent folder sync will also stop."
		}
	}
	return text + "\n\nChoose Quit Tray to keep this peer running."
}

func (a *App) stopPeer(ctx context.Context) error {
	_, cfg := a.selection()
	p, err := a.readPeer(ctx, cfg)
	if err != nil && cfg.Profile != "" {
		return fmt.Errorf("cannot confirm the active peer: %w", err)
	}
	if err := a.question("Stop GoSync?", stopWarning(p)); err != nil {
		return err
	}
	if p.PID != 0 {
		current, err := a.readPeer(ctx, cfg)
		if err != nil || current.PID != p.PID || current.Owner != p.Owner {
			return errors.New("peer changed while confirming the stop, check Activity and try again")
		}
	}
	if cfg.Profile != "" {
		_, err := a.client.Run.Run(ctx, a.client.Binary, "peer", "stop", "--force", "--profile", cfg.Profile)
		return err
	}
	if cfg.ConfigPath == "" {
		return errors.New("stop this host through its owner")
	}
	return a.control.Stop(ctx, cfg)
}

func (a *App) toggleLogin(ctx context.Context) error {
	path, cfg := a.selection()
	s, err := a.native.Inspect(ctx)
	if err != nil {
		return err
	}
	if s.Installed && s.ConfigPath != path {
		return errors.New("another configuration owns the login service")
	}
	if !s.Installed {
		if cfg.Profile == "" {
			return errors.New("start the selected service first")
		}
		if err = a.native.InstallPeer(ctx, cfg.Profile); err != nil {
			return err
		}
	}
	return a.native.Enable(ctx, !s.Enabled)
}

func (a *App) readPeer(ctx context.Context, cfg configfile.Description) (control.Activity, error) {
	if cfg.StateDir == "" {
		return control.Activity{}, control.ErrUnavailable
	}
	c := control.NewClient(control.SocketPath(cfg.StateDir))
	defer c.Close()
	probe, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	p, err := c.Activity(probe)
	if err != nil {
		return p, err
	}
	if control.SocketPath(p.StateDir) != control.SocketPath(cfg.StateDir) || (cfg.Profile != "" && cfg.FolderID != "" && cfg.FolderID != p.Group) {
		return control.Activity{}, fmt.Errorf("the peer identity has changed")
	}
	return p, nil
}

func (a *App) inspect(ctx context.Context, cfg configfile.Description) (status.Service, error) {
	if cfg.StateDir == "" {
		return status.Service{State: status.Stopped}, nil
	}
	if cfg.Profile != "" {
		path, err := a.native.ManagedPath()
		if err != nil {
			return status.Service{}, err
		}
		if path != cfg.Profile {
			return status.Service{State: status.Stopped}, nil
		}
	}
	return a.native.Inspect(ctx)
}

func canStop(m status.Model, s status.Service) bool {
	if m.Peer != nil && m.Peer.Owner == "detached" {
		return true
	}
	return s.Installed && (s.State == status.Running || s.State == status.Starting || s.State == status.Failed)
}

func (a *App) peerAction(ctx context.Context, action, job, device string) error {
	_, cfg := a.selection()
	p, err := a.readPeer(ctx, cfg)
	if err != nil {
		return fmt.Errorf("start this peer first: %w", err)
	}
	switch action {
	case "peer-settings":
		// A stale window may outlive the peer or a profile switch.
		if p.LAN == "yolo" && !p.LocalOnly && !p.Insecure {
			for _, receiver := range p.Downloads.Peers {
				if receiver.ID == device && receiver.Online && receiver.Role != peerprofile.Interactive {
					return a.native.OpenDownloads(ctx, cfg.StateDir, cfg.Profile, "", device)
				}
			}
		}
		return errors.New("this YOLO receiver is no longer available")
	case "search":
		return a.native.OpenDownloads(ctx, cfg.StateDir, cfg.Profile, job, device)
	case "downloads-folder":
		if p.Downloads.Folder == "" {
			return errors.New("choose a download location first")
		}
		if _, err = os.Stat(p.Downloads.Folder); err != nil {
			return fmt.Errorf("open the download location after its first use: %w", err)
		}
		return a.native.Open(ctx, p.Downloads.Folder)
	case "toggle-sync":
		if p.Permanent == nil || !p.Permanent.Configured {
			return errors.New("no permanent folder configured")
		}
		if !p.Permanent.Running {
			if err = a.question("Resume folder sync?", "Resume sending and receiving changes in the selected shared folder?"); err != nil {
				return err
			}
		}
		c := control.NewClient(control.SocketPath(cfg.StateDir))
		defer c.Close()
		return c.Permanent(ctx, !p.Permanent.Running)
	}
	return errors.New("unknown peer action")
}

func (a *App) viewPeerLogs(ctx context.Context) error {
	_, cfg := a.selection()
	if cfg.Profile != "" {
		owner, err := a.native.ManagedPath()
		if err != nil {
			return err
		}
		if owner != cfg.Profile {
			file, err := os.Open(filepath.Join(cfg.Profile, "host.log"))
			if err != nil {
				return err
			}
			defer file.Close()
			st, err := file.Stat()
			if err != nil {
				return err
			}
			if !st.Mode().IsRegular() {
				return errors.New("expected a regular log file")
			}
			data := make([]byte, min(st.Size(), 256<<10))
			if _, err = file.ReadAt(data, st.Size()-int64(len(data))); err != nil {
				return err
			}
			return a.native.ShowText(ctx, "Recent peer logs", string(data))
		}
	}
	return a.native.ViewLogs(ctx)
}
