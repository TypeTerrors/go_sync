package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	"github.com/mattn/go-isatty"
)

const peerUsage = `gosync                       Send only, attach to a service or run a saved sync workspace
gosync --service             Start or reuse a persistent download peer
gosync --service --foreground  Run under Docker or a supervisor
gosync --yolo                Send, receive and share receiving controls with a password group
gosync --tray                Open native controls for a persistent peer
gosync --status [--json]     Inspect the selected peer without starting it

gosync --mode=terminal       Open search and transfers on this peer
gosync --mode=terminal --network -    Set the shared LAN phrase privately
    [--lan-interface NAME]            Use one interface for Named LAN or YOLO
gosync peer interfaces               List eligible interfaces without starting a peer
gosync peer admin --help             Manage local grants for private receivers
gosync --setup               Choose Solo, Cascade or Folder Sync in the terminal
gosync --mode=desktop        Open the installed native tray
gosync --mode=background     Start this peer or return its current status
gosync peer status [--json]  Inspect without starting anything
gosync peer start            Start in the background (same as --mode=background)
gosync peer attach           Start or reuse a service and display its status
gosync peer stop [--force]   Stop the selected local background peer
gosync peer select --profile DIR | --config FILE
                             Remember a previously initialized peer

Choose a single --profile DIR, --config FILE or --state-dir DIR when
opening a peer. Existing scripts can keep running gosync --config FILE.
`

func peerArgs(args []string) error {
	if len(args) == 0 || helpRequested(args[0]) {
		fmt.Print(peerUsage)
		return nil
	}
	switch args[0] {
	case "admin":
		return peerAdminCommand(args[1:])
	case "interfaces":
		if len(args) != 1 {
			return errors.New("usage: gosync peer interfaces")
		}
		return listLANInterfaces()
	case "stop":
		args[0] = "shutdown"
	case "start":
		args[0] = "background"
	case "status", "select", "attach":
	default:
		return fmt.Errorf("unknown peer command %q, see gosync peer --help", args[0])
	}
	return downloadsCommand(args)
}

func launchMode(args []string) error {
	_, rest, found := strings.Cut(args[0], "=")
	args = args[1:]
	if !found {
		if len(args) == 0 {
			return errors.New("choose --mode=desktop, --mode=terminal or --mode=background")
		}
		rest, args = args[0], args[1:]
	}
	switch rest {
	case "terminal":
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			return errors.New("expected terminal flags after --mode=terminal")
		}
		return downloadsCommand(args)
	case "desktop", "background":
		return downloadsCommand(append([]string{rest}, args...))
	}
	return errors.New("choose --mode=desktop, --mode=terminal or --mode=background")
}

func openDesktop(ctx context.Context, o downloadOptions) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	path := filepath.Join(filepath.Dir(exe), "gosync-desktop")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return errors.New("install the native GoSync desktop package or run gosync --mode=terminal")
	}
	if len(o.networkKey) > 0 || o.link != nil {
		o.action = "background"
		if err := o.resolve(ctx); err != nil {
			return err
		}
		c, err := o.attach(ctx)
		if err != nil {
			return err
		}
		c.Close()
		o.explicit = true
	}
	var args []string
	if o.setup {
		args = []string{"--setup"}
	}
	if o.explicit {
		args = []string{"--profile", string(o.profile)}
	}
	for key, value := range map[string]string{"--config": o.config, "--state-dir": o.state} {
		if value != "" {
			abs, err := filepath.Abs(value)
			if err != nil {
				return err
			}
			args = []string{key, abs}
		}
	}
	cmd := desktopCommand(path, args, os.Stderr)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func desktopCommand(path string, args []string, stderr *os.File) *exec.Cmd {
	cmd := exec.Command(path, args...)
	// A detached tray can outlive its launcher by days. Keep terminal and
	// log-file diagnostics, but let callers collecting output reach EOF as
	// soon as the launcher exits, even when stderr shares stdout's pipe.
	if info, err := stderr.Stat(); err == nil && info.Mode()&(os.ModeNamedPipe|os.ModeSocket) == 0 {
		cmd.Stderr = stderr
	}
	detachHost(cmd)
	return cmd
}

func (p downloadProfile) savedOptions() (map[string]string, error) {
	b, err := os.ReadFile(p.path("host-options.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var saved map[string]string
	if err := json.Unmarshal(b, &saved); err != nil {
		return nil, fmt.Errorf("read peer settings: %w", err)
	}
	if value, ok := saved["send-only"]; ok && (value != "true" || saved["receive-mode"] != "") {
		return nil, errors.New("invalid send-only profile, review setup")
	}
	return saved, nil
}

var errSendOnly = errors.New("this YOLO profile is send only, open it in the terminal or choose a receiver in setup")

func (o *downloadOptions) loadOptions(flags *flag.FlagSet) error {
	explicit := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	o.resetMode, o.resetFolder = explicit["receive-mode"], explicit["folder"]
	saved, err := o.profile.savedOptions()
	if err != nil {
		return err
	}
	for k, v := range saved {
		if k == "send-only" {
			// Only the reviewed setup can set this policy. It is not a host
			// flag that a tray, background launcher or peer can override.
			o.sendOnly = true
			continue
		}
		if flags.Lookup(k) == nil || k == "profile" || k == "network" || k == "yolo" || k == "foreground" || k == "json" || k == "state-dir" || k == "config" {
			return fmt.Errorf("unknown saved peer option %q", k)
		}
		if !explicit[k] {
			if err := flags.Set(k, v); err != nil {
				return fmt.Errorf("peer option %s: %w", k, err)
			}
		}
	}
	o.prefs = map[string]string{}
	flags.Visit(func(f *flag.Flag) {
		if f.Name != "profile" && f.Name != "network" && f.Name != "yolo" && f.Name != "json" && f.Name != "foreground" {
			o.prefs[f.Name] = f.Value.String()
		}
	})
	if o.sendOnly {
		if o.resetMode || o.localOnly || o.noMDNS || o.inviteOnly || o.addresses != "" {
			return errSendOnly
		}
		o.prefs["send-only"], o.mode = "true", "off"
	}
	if o.localOnly {
		if o.addresses != "" {
			return errors.New("remove explicit peers before using local-only mode")
		}
		o.noMDNS = true
		o.mode = "off"
	}
	return nil
}

// Save only after obtaining exclusive state ownership and opening the host.
// A second launcher or failed command must not overwrite the running settings.
func (o downloadOptions) saveOptions() error {
	if o.yolo && !o.sendOnly {
		o.prefs["receive-mode"] = o.mode
	}
	if _, ok := o.prefs["incoming-folder"]; ok {
		o.prefs["incoming-folder"] = o.incoming
	}
	if _, ok := o.prefs["folder"]; ok {
		o.prefs["folder"] = o.folder
	}
	if err := statefile.Write(o.profile.path("host-options.json"), o.prefs); err != nil {
		return err
	}
	if err := os.Remove(o.profile.path("state", "stopped.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (o downloadOptions) stateDir() string {
	if o.state != "" {
		return o.state
	}
	return o.profile.path("state")
}

func (o downloadOptions) selection() peerprofile.Selection {
	if o.config != "" {
		return peerprofile.Selection{Config: o.config}
	}
	if o.state != "" {
		return peerprofile.Selection{}
	}
	return peerprofile.Selection{Profile: string(o.profile)}
}

func (o *downloadOptions) resolve(ctx context.Context) error {
	if o.action == "host" {
		return nil
	}
	if o.action == "select" && !o.explicit && o.config == "" {
		return errors.New("peer select needs --profile or --config")
	}
	if !o.explicit && o.config == "" && o.state == "" {
		dir, err := peerprofile.Dir()
		if err != nil {
			return err
		}
		var s peerprofile.Selection
		if o.action == "" && o.peerSettingsID == "" && isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd()) {
			s, err = pickStartup(ctx, dir)
		} else {
			s, err = peerprofile.Resolve(dir)
		}
		if err != nil {
			return err
		}
		if s.Config != "" {
			if o.action == "invite" || o.action == "join" || o.action == "start" || o.action == "stop" {
				return errors.New("selected peer uses a managed configuration, use gosync peer status or specify a separate --profile explicitly")
			}
			o.config = s.Config
		} else {
			o.profile = downloadProfile(s.Profile)
			o.preferService = o.action == "" && s.Launch == peerprofile.Service
		}
	}
	if o.config != "" || o.state != "" {
		var err error
		if o.config != "" {
			o.config, err = filepath.Abs(o.config)
			if err != nil {
				return err
			}
		}
		o.state, err = controlState(o.state, o.config)
		if err != nil {
			return err
		}
		if len(o.hostFlags) > 0 || len(o.networkKey) > 0 || o.link != nil {
			return errors.New("edit the managed configuration to change its startup settings")
		}
	}
	return nil
}

type peerStatus struct {
	control.Activity
	Running         bool   `json:"running"`
	ManuallyStopped bool   `json:"manually_stopped,omitempty"`
	Profile         string `json:"profile,omitempty"`
	Config          string `json:"config,omitempty"`
	Socket          string `json:"socket"`
}

func (o downloadOptions) probe(ctx context.Context, c *control.Client) (peerStatus, error) {
	s := peerStatus{Profile: o.selection().Profile, Config: o.config, Socket: control.SocketPath(o.stateDir())}
	s.StateDir = o.stateDir()
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	activity, err := c.Activity(probe)
	if errors.Is(err, control.ErrUnavailable) {
		if s.Profile != "" {
			_, statErr := os.Stat(o.profile.path("state", "stopped.json"))
			s.ManuallyStopped = statErr == nil
		}
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("cannot read the selected peer, check the host version and state: %w", err)
	}
	if control.SocketPath(activity.StateDir) != s.Socket {
		return s, errors.New("controller reported a different state directory")
	}
	if o.state == "" {
		group, err := groupID(o.profile.path("group", "identity", "ca.pem"))
		if err != nil {
			return s, err
		}
		if activity.Group != group || activity.Owner == "daemon" {
			return s, errors.New("host belongs to a different peer profile")
		}
	} else if o.config != "" {
		v, err := readConfigValues(o.config)
		if err != nil {
			return s, err
		}
		ca := v["tls-ca"]
		if ca != "" && !filepath.IsAbs(ca) {
			ca = filepath.Join(filepath.Dir(o.config), ca)
		}
		group, err := groupID(ca)
		if err != nil {
			return s, err
		}
		if group != activity.Group || activity.Insecure != (v["insecure"] == "true") || activity.Owner != "daemon" {
			return s, errors.New("host trust group differs from the selected configuration")
		}
	}
	s.Activity, s.Running = activity, true
	return s, nil
}

func (o downloadOptions) attach(ctx context.Context) (*control.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var dir string
	if o.selecting != nil {
		var err error
		dir, err = peerprofile.Dir()
		if err != nil {
			return nil, err
		}
		if o.action != "" || o.state != "" || o.selecting.Profile != string(o.profile) || filepath.Dir(string(o.profile)) != dir {
			return nil, errors.New("invalid setup selection")
		}
		lock, err := peerprofile.Lock(ctx, dir)
		if err != nil {
			return nil, err
		}
		defer lock.Close()
	}
	if o.state == "" && o.action != "stop" && o.action != "list" && o.peerSettingsID == "" {
		acquire := peerprofile.Lock
		if o.selecting != nil {
			acquire = peerprofile.LockExisting
		}
		lock, err := acquire(ctx, string(o.profile))
		if err != nil {
			return nil, err
		}
		defer lock.Close()
	}
	if o.selecting != nil {
		if err := checkDownload(dir, *o.selecting); err != nil {
			return nil, err
		}
	}
	c := control.NewClient(control.SocketPath(o.stateDir()))
	s, err := o.probe(ctx, c)
	if err == nil && s.Running {
		err = o.checkRunningNetwork(s)
		if err == nil && len(o.hostFlags) > 0 && !o.sameOptions() {
			err = errors.New("host is running, stop it before changing startup options")
		} else if err == nil && s.Downloads.Device.ID == "" {
			err = errors.New("downloads are unavailable on this host, inspect its logs")
		}
	} else if err == nil && (o.action == "list" || o.peerSettingsID != "") {
		// Inspection must never turn a closed send-only laptop into a receiver.
		// A peer can also disappear between a script's status and list calls.
		err = errors.New("no peer is running, open GoSync or start its service before listing")
	} else if err == nil {
		err = o.startPeer(ctx, c)
		if err == nil {
			s, err = o.probe(ctx, c)
			if err == nil && !s.Running {
				err = errors.New("peer stopped during startup")
			}
		}
	}
	if err == nil && o.selecting != nil {
		err = checkSelectedHost(*o.selecting, s)
	}
	if err == nil && s.Role == peerprofile.Service && s.CanSwitch && o.action == "" {
		// Count terminals on a persistent host without changing its lifetime.
		// This protects another window during Stop & switch.
		err = c.HoldTerminal(ctx)
	}
	if err == nil && s.Role == peerprofile.Interactive {
		switch o.action {
		case "":
			err = c.HoldTerminal(ctx)
		case "attach", "background", "start":
			err = c.StartService(ctx)
		}
	}
	if err == nil && o.selecting != nil {
		// Pin only after successful attachment. A failed write releases the
		// temporary host without turning it into a background service.
		err = peerprofile.Save(dir, o.selecting.Selection)
		if err == nil && o.preferService && s.Role == peerprofile.Interactive {
			if err = c.StartService(ctx); err != nil {
				err = fmt.Errorf("default saved, but receiving could not start: %w", err)
			}
		}
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (o downloadOptions) sameOptions() bool {
	if o.action != "background" || o.state != "" {
		return false
	}
	saved, err := o.profile.savedOptions()
	if err != nil {
		return false
	}
	for _, arg := range o.hostFlags {
		key, val, _ := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if key == "incoming-folder" {
			val = o.incoming
		}
		if key == "folder" {
			val = o.folder
		}
		if existing, ok := saved[key]; !ok || existing != val {
			return false
		}
	}
	return true
}

func (o downloadOptions) startPeer(ctx context.Context, c *control.Client) error {
	// Only an explicit Restart confirmation can override a manual stop
	// from setup. A remembered default alone never restarts a stopped peer.
	explicit := o.action == "background" || o.action == "start" || o.selecting != nil && o.selecting.Stopped
	if o.action == "stop" {
		return errors.New("peer is already stopped")
	}
	if o.state == "" && !explicit {
		if _, err := os.Stat(o.profile.path("state", "stopped.json")); err == nil {
			return errors.New("peer was stopped, start it with gosync --service or Start GoSync in the tray")
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if managed, err := o.startManaged(ctx, c, explicit); managed || err != nil {
		return err
	}
	if o.state != "" {
		return fmt.Errorf("selected daemon is stopped, start its owning service first (%s)", o.state)
	}
	hasGroup, err := o.profile.hasGroup()
	if err != nil {
		return err
	}
	saved, err := o.profile.networkSettings()
	if err != nil {
		return err
	}
	if len(o.networkKey) > 0 {
		if saved != nil && (o.yolo || passwordLAN(saved.Mode)) {
			if err = o.checkSavedNetwork(); err != nil {
				return err
			}
		} else if saved == nil && hasGroup {
			return errors.New("this peer uses invitations, use a new --profile for a named network")
		}
	}
	options, err := o.profile.savedOptions()
	if err != nil {
		return err
	}
	sendOnly := options["send-only"] == "true"
	if sendOnly && (saved == nil || saved.Mode != autolan.YOLO || o.action != "") {
		return errSendOnly
	}
	// Report a missing saved interface directly in the launching terminal.
	// The child rechecks the link before binding its own sockets.
	if o.link == nil {
		if name, ok := options["lan-interface"]; ok {
			if err := (lanInterfaceFlag{&o}).Set(name); err != nil {
				return err
			}
		}
	}
	if err := o.checkLink(); err != nil {
		return err
	}
	if o.link != nil {
		o.hostFlags = append(o.hostFlags, "--lan-interface="+o.link.Name())
	}
	yolo := o.yolo || saved != nil && saved.Mode == autolan.YOLO
	temporary := o.action == "" && (sendOnly || !(o.preferService || yolo) || o.selecting != nil)
	if o.selecting != nil {
		if err := stopPrevious(ctx, *o.selecting); err != nil {
			return err
		}
	}
	if err := o.profile.launch(ctx, c, o.hostFlags, o.networkKey, temporary, yolo); err != nil {
		return err
	}
	status, err := o.probe(ctx, c)
	if err != nil {
		return err
	}
	if !status.Running {
		return errors.New("peer stopped during startup")
	}
	return o.checkRunningNetwork(status)
}

func (o downloadOptions) peerCommand(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if o.action == "select" {
		dir, err := peerprofile.Dir()
		if err != nil {
			return err
		}
		if err = peerprofile.Save(dir, o.selection()); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(o.selection())
	}
	var c *control.Client
	if o.action == "background" || o.action == "attach" {
		var err error
		c, err = o.attach(ctx)
		if err != nil {
			return err
		}
	} else {
		c = control.NewClient(control.SocketPath(o.stateDir()))
	}
	defer c.Close()
	s, err := o.probe(ctx, c)
	if err != nil {
		return err
	}
	if s.Running && o.action == "shutdown" {
		if s.Busy() && !o.force {
			return errors.New("peer has active work, stopping interrupts all local jobs. Repeat peer stop with --force to confirm")
		}
		switch s.Owner {
		case "detached":
			if _, err = c.Download(ctx, dm.Request{Action: "stop"}); err != nil {
				return err
			}
		case "service", "daemon":
			if err = o.stopManaged(ctx, s); err != nil {
				return err
			}
		default:
			return errors.New("the foreground host is externally supervised, stop it using its owner")
		}
		for {
			if _, err = os.Lstat(s.Socket); os.IsNotExist(err) {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
		s, err = o.probe(ctx, c)
		if err != nil {
			return err
		}
		if s.Running {
			return errors.New("peer has been restarted by its supervisor")
		}
	}
	if !o.asJSON {
		fmt.Print(peerSummary(s))
		return nil
	}
	return json.NewEncoder(os.Stdout).Encode(s)
}
