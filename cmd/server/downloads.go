package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/mattn/go-isatty"
)

type downloadOptions struct {
	temporary, foreground, sendOnly              bool
	selecting                                    *cascade.SavedProfile
	preferService                                bool
	lifetime                                     *peerprofile.Lifetime
	setup, inviteOnly, yolo                      bool
	networkKey                                   []byte
	lan                                          *autolan.Network
	link                                         *autolan.Link
	asJSON                                       bool
	sfw                                          *bool
	routes                                       map[string]dm.Choice
	incoming                                     string
	resetMode, resetFolder, confirm              bool
	jobID, deviceID, peerSettingsID              string
	action, arg, state, config                   string
	profile                                      downloadProfile
	explicit                                     bool
	folder, name, mode, addresses, identity, out string
	noMDNS, noDHT, localOnly, force              bool
	owner                                        string
	prefs                                        map[string]string
	port, fanout                                 int
	peers                                        peerFlags
	hostFlags                                    []string
}

const downloadsUsage = `gosync downloads [options]             Open search and live transfers
gosync downloads search [QUERY] [--sfw]  Search all categories (empty to browse)
gosync downloads add INPUT             File path, HTTP(S) URL, magnet or info hash
    [--peer DEVICE] [--destination DEVICE=ID@REVISION|default]
gosync downloads list                  Show the running peer's devices, files, jobs and ranges
gosync downloads pause|resume|retry|cancel|forget ID
gosync downloads resume ID --confirm              Approve an unexpected ZIP from search
gosync downloads accept ID [--folder DIR]
gosync downloads move ID --folder DIR [--confirm]  Relocate this copy (confirm once complete)
gosync downloads move ID --destination DEVICE=ID@REVISION|default  Request an active peer move
gosync destinations --help             Manage receiving and named folders
gosync downloads start|stop            Manage the standalone background host
gosync downloads host                  Run the standalone host in the foreground
gosync --mode=terminal --network -     Set a shared LAN phrase privately
gosync --yolo                         Share receiving controls with a password group
    [--lan-interface NAME]             Limit Named LAN or YOLO to one local interface
gosync downloads --peer-settings ID    Open settings for one online receiver
gosync --setup                         Solo, Cascade or Folder Sync
gosync downloads invite --name NAME --out NEW_DIR
gosync downloads join --identity DIR   Enroll a fresh profile with an invitation

Listing never starts a peer. Use gosync --status to check whether it is running.
Use --json with search, list or start for full details. Pipes use JSON automatically.
Put options after the command and its input. Quote magnets and URLs.
`

func parseDownloadOptions(args []string) (downloadOptions, error) {
	var o downloadOptions
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		o.action, args = args[0], args[1:]
	}
	switch o.action {
	case "search", "add", "pause", "resume", "retry", "accept", "move", "cancel", "forget":
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			o.arg, args = args[0], args[1:]
		} else if o.action != "search" {
			return o, fmt.Errorf("downloads %s needs an input or job ID before flags", o.action)
		}
	case "help":
		args = []string{"--help"}
	case "", "start", "host", "stop", "invite", "join", "list", "status", "select", "background", "attach", "shutdown", "desktop":
	default:
		return o, fmt.Errorf("unknown downloads command %q, see gosync downloads --help", o.action)
	}
	flags := flag.NewFlagSet("downloads "+o.action, flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprint(flags.Output(), downloadsUsage); flags.PrintDefaults() }
	profile := flags.String("profile", "", "Standalone profile directory (default: user config / gosync / cascade)")
	var network string
	var sfw bool
	switch o.action {
	case "", "host", "background", "start", "desktop":
		flags.StringVar(&network, "network", "", "Shared LAN phrase for this profile (use - for hidden prompt or stdin)")
		flags.BoolVar(&o.yolo, "yolo", false, "Prompt for a YOLO password to share receiving controls with the group")
		flags.Var(lanInterfaceFlag{&o}, "lan-interface", "Exact local interface name for Named LAN (gosync peer interfaces)")
	}
	if o.action == "" || o.action == "desktop" {
		flags.BoolVar(&o.setup, "setup", false, "Review and apply a new setup without changing existing profiles")
	}
	switch o.action {
	case "status", "attach", "shutdown", "background", "list", "start", "search":
		flags.BoolVar(&o.asJSON, "json", !isatty.IsTerminal(os.Stdout.Fd()), "Print full results as JSON")
	}
	switch o.action {
	case "invite":
		flags.StringVar(&o.out, "out", "", "New private output directory")
		flags.StringVar(&o.name, "name", "", "Device name")
	case "join":
		flags.StringVar(&o.identity, "identity", "", "Invitation directory from the first device")
	case "host", "start", "background":
		flags.BoolVar(&o.inviteOnly, "invite-only", false, "Initialize a new private group instead of automatic LAN sharing")
		if o.action == "background" {
			flags.BoolVar(&o.foreground, "foreground", false, "Run the service in this process for Docker or a supervisor")
			flags.StringVar(&o.state, "state-dir", "", "Existing daemon state directory")
			flags.StringVar(&o.config, "config", "", "Existing configuration")
		}
		flags.BoolVar(&o.localOnly, "local-only", false, "Use this computer only, without LAN sharing")
		flags.StringVar(&o.name, "name", "", "Device name")
		flags.StringVar(&o.folder, "folder", "", "Download directory (default: ~/Downloads/GoSync)")
		flags.StringVar(&o.incoming, "incoming-folder", "", "Separate inbox for temporary folder transfers")
		flags.StringVar(&o.mode, "receive-mode", "automatic", "automatic, manual or off")
		flags.IntVar(&o.port, "port", 0, "Listen port (0 for an available port)")
		flags.IntVar(&o.fanout, "fanout", 2, "Preferred relay fanout, 0 for full mesh")
		flags.BoolVar(&o.noMDNS, "no-mdns", false, "Disable multicast discovery")
		flags.BoolVar(&o.noDHT, "no-dht", false, "Disable DHT for magnet downloads")
		flags.StringVar(&o.addresses, "peers", "", "Additional comma-separated host:port addresses")
	case "search":
		flags.BoolVar(&sfw, "sfw", false, "Hide likely adult search results for this query (default: profile setting, --sfw=false to show all)")
	case "stop":
	default:
		flags.StringVar(&o.state, "state-dir", "", "Attach to a running daemon by state directory")
		flags.StringVar(&o.config, "config", "", "Attach to a running daemon by configuration")
		if o.action == "" {
			flags.StringVar(&o.jobID, "job", "", "Open a download by ID")
			flags.StringVar(&o.deviceID, "device", "", "Inspect a specific copy of --job")
			flags.StringVar(&o.peerSettingsID, "peer-settings", "", "Open settings for a receiver by full device ID on a running peer")
		}
		if o.action == "shutdown" {
			flags.BoolVar(&o.force, "force", false, "Confirm stopping active jobs")
		}
		if o.action == "add" || o.action == "accept" || o.action == "move" {
			flags.StringVar(&o.folder, "folder", "", "Destination directory")
		}
		if o.action == "move" {
			flags.BoolVar(&o.confirm, "confirm", false, "Confirm moving a finished local copy")
			flags.Func("destination", "Request DEVICE=ID@REVISION or DEVICE=default", o.destination)
		}
		if o.action == "resume" {
			flags.BoolVar(&o.confirm, "confirm", false, "Approve an unexpected ZIP from search")
		}
		if o.action == "add" {
			flags.Var(&o.peers, "peer", "Restrict mirroring to this device ID (repeatable)")
			flags.Func("destination", "Request a named location as DEVICE=ID@REVISION (repeatable)", o.destination)
		}
	}
	// A password must never be passed as a flag value or echoed in a parse error.
	for _, arg := range args {
		if strings.HasPrefix(arg, "--yolo=") || strings.HasPrefix(arg, "-yolo=") {
			return o, errors.New("use --yolo without a value and enter the password at the prompt")
		}
	}
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if o.action == "move" {
		if o.folder == "" && len(o.routes) != 1 || o.folder != "" && len(o.routes) != 0 || len(o.routes) > 0 && o.confirm {
			return o, errors.New("choose either --folder DIR [--confirm] or one --destination DEVICE=ID@REVISION")
		}
	}
	if flags.NArg() != 0 {
		return o, errors.New("unexpected argument, quote inputs containing spaces")
	}
	if o.state != "" && o.config != "" || *profile != "" && (o.state != "" || o.config != "") {
		return o, errors.New("choose one of --state-dir, --config or --profile")
	}
	if o.foreground {
		if o.state != "" || o.config != "" {
			return o, errors.New("use --service --foreground with a standalone --profile")
		}
		o.action = "host"
	}
	o.explicit = *profile != ""
	if !o.explicit {
		dir, err := os.UserConfigDir()
		if err != nil {
			return o, err
		}
		*profile = filepath.Join(dir, "gosync", "cascade")
	}
	path, err := filepath.Abs(*profile)
	o.profile = downloadProfile(path)
	if err != nil {
		return o, err
	}
	if o.action == "host" {
		if err = o.loadOptions(flags); err != nil {
			return o, err
		}
	}
	givenNetwork, givenSettings := false, false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "sfw" {
			o.sfw = &sfw
		}
		if f.Name == "network" {
			givenNetwork = true
		}
		if f.Name == "peer-settings" {
			givenSettings = true
		}
	})
	if givenSettings {
		_, invalid := hex.DecodeString(o.peerSettingsID)
		if invalid != nil || len(o.peerSettingsID) != 32 || o.setup || o.yolo || givenNetwork || o.link != nil || o.jobID != "" || o.deviceID != "" {
			return o, errors.New("--peer-settings needs one full device ID without a job, setup or network changes")
		}
	}
	if o.setup && (o.explicit || o.config != "" || o.state != "" || o.yolo || givenNetwork || o.link != nil || o.jobID != "" || o.deviceID != "") {
		return o, errors.New("--setup requires the default device, without --network or selectors")
	}
	if o.link != nil && (o.inviteOnly || o.localOnly || o.noMDNS || o.addresses != "" || o.config != "" || o.state != "") {
		return o, errors.New("--lan-interface requires standalone Named LAN discovery without manual peers")
	}
	if o.yolo && givenNetwork {
		return o, errors.New("choose either --yolo or --network")
	}
	if givenNetwork || o.yolo {
		if o.inviteOnly || o.localOnly || o.noMDNS || o.addresses != "" || o.config != "" || o.state != "" {
			return o, errors.New("--network or --yolo requires standalone LAN discovery without explicit peers")
		}
		if o.yolo {
			network = "-"
		}
		if o.networkKey, err = readPasswordKey(network, o.yolo); err != nil {
			return o, err
		}
	}
	if o.action == "start" || o.action == "host" || o.action == "background" {
		if o.port < 0 || o.port > 65535 || o.fanout < 0 || o.fanout > 32 {
			return o, errors.New("port must be 0–65535 and fanout must be 0–32")
		}
		switch o.mode {
		case "automatic", "manual", "off":
		default:
			return o, errors.New("choose automatic, manual or off for --receive-mode")
		}
		if o.addresses != "" {
			for _, addr := range strings.Split(o.addresses, ",") {
				host, service, err := net.SplitHostPort(addr)
				port, parseErr := strconv.ParseUint(service, 10, 16)
				if err != nil || host == "" || parseErr != nil || port == 0 {
					return o, fmt.Errorf("invalid peer %q, use host:port", addr)
				}
			}
		}
	}
	if o.incoming != "" {
		o.incoming, err = filepath.Abs(o.incoming)
		if err != nil {
			return o, err
		}
	}
	if o.folder != "" {
		abs, err := filepath.Abs(o.folder)
		if err != nil {
			return o, err
		}
		o.folder = abs
	}
	if o.action == "start" || o.action == "background" {
		flags.Visit(func(f *flag.Flag) {
			if f.Name != "network" && f.Name != "yolo" && f.Name != "lan-interface" && f.Name != "profile" && f.Name != "state-dir" && f.Name != "config" && f.Name != "json" {
				o.hostFlags = append(o.hostFlags, "--"+f.Name+"="+f.Value.String())
			}
		})
	}
	return o, nil
}

func downloadsCommand(args []string) error {
	o, err := parseDownloadOptions(args)
	if err != nil {
		return err
	}
	if !control.Supported() {
		return errors.New("downloads currently requires macOS or Linux")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	err = o.execute(ctx)
	if o.action == "" {
		return terminalExit(ctx, err)
	}
	return err
}

// A signal detaches the UI. Logging normal cancellation after Bubble Tea
// releases the TTY can start a second terminal color query during shutdown.
// Preserve unrelated failures and interruptions of non-interactive commands.
func terminalExit(ctx context.Context, err error) error {
	if ctx.Err() == context.Canceled && errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// A switch always gets a new UI and client. Release the old terminal lease
// first, and never carry a job, device filter or host flags to another peer.
func (o downloadOptions) terminal(ctx context.Context) error {
	for {
		next, err := o.terminalSession(ctx)
		if err != nil || next == nil {
			return err
		}
		o = downloadOptions{profile: downloadProfile(next.Profile), explicit: true,
			selecting: next, preferService: next.Launch == peerprofile.Service}
	}
}

func (o downloadOptions) terminalSession(ctx context.Context) (*cascade.SavedProfile, error) {
	settings, err := catalog.Load(string(o.profile))
	if err != nil {
		return nil, err
	}
	c, err := o.attach(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if o.deviceID != "" && o.jobID == "" {
		return nil, errors.New("--device needs --job")
	}
	focus := cascade.Focus{JobID: o.jobID, DeviceID: o.deviceID}
	if o.peerSettingsID != "" {
		snap, err := c.DownloadView(ctx, "")
		if err != nil {
			return nil, err
		}
		for _, p := range snap.Peers {
			if p.ID == o.peerSettingsID && p.Online && p.Role != peerprofile.Interactive {
				focus.Receiver = &p
				break
			}
		}
		if focus.Receiver == nil {
			return nil, errors.New("that receiver is no longer online")
		}
	}
	if o.jobID != "" {
		snap, err := c.DownloadView(ctx, o.jobID)
		if err != nil {
			return nil, err
		}
		found := false
		for _, job := range snap.Jobs {
			if job.ID == o.jobID && (o.deviceID == "" || job.Device(o.deviceID).ID != "") {
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("that download or device is no longer available")
		}
	}
	dir, err := peerprofile.Dir()
	if err != nil {
		return nil, err
	}
	return cascade.RunAt(ctx, c, settings, catalog.Search, focus, setupOptions(dir, true))
}

func (o downloadOptions) execute(ctx context.Context) error {
	if o.action == "desktop" {
		return openDesktop(ctx, o)
	}
	if o.setup {
		return runSetup(ctx)
	}
	if err := o.resolve(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	var err error
	switch o.action {
	case "host":
		o.owner = "foreground"
		o.temporary = os.Getenv("GOSYNC_HOST_OWNER") == "terminal"
		if o.temporary || os.Getenv("GOSYNC_HOST_OWNER") == "detached" {
			o.owner = "detached"
		}
		if os.Getenv("GOSYNC_HOST_OWNER") == "service" {
			o.owner = "service"
		}
		return o.profile.run(o)
	case "status", "select", "shutdown", "background", "attach":
		return o.peerCommand(ctx)
	case "invite":
		if o.name == "" || o.out == "" {
			return errors.New("invite requires --name and --out")
		}
		if err = o.profile.init(""); err != nil {
			return err
		}
		if _, err = os.Stat(o.profile.path("group", "lan.json")); err == nil {
			return errors.New("automatic LAN peers need no invitation. For an invitation-only group use --profile with a new directory")
		} else if !os.IsNotExist(err) {
			return err
		}
		if _, err = os.Stat(o.profile.path("group", "authority")); os.IsNotExist(err) {
			return errors.New("create invitations on the device that started this group")
		}
		return issuePeer(o.profile.path("group", "authority"), o.out, o.name, 3650)
	case "join":
		if o.identity == "" {
			return errors.New("join requires --identity")
		}
		if err = o.profile.init(o.identity); err != nil {
			return err
		}
		fmt.Println("Enrolled. Run gosync downloads to connect.")
		return nil
	case "":
		if !isatty.IsTerminal(os.Stdin.Fd()) || !isatty.IsTerminal(os.Stdout.Fd()) {
			return errors.New("open downloads in a terminal, or use gosync downloads list")
		}
		return o.terminal(ctx)
	case "search":
		settings, err := catalog.Load(string(o.profile))
		if err != nil {
			return err
		}
		if o.sfw != nil {
			settings.SFWOnly = *o.sfw
		}
		var results []catalog.Result
		for b := range catalog.Search(ctx, settings, o.arg) {
			if b.Err != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", b.Provider, b.Err)
			}
			results = b.AppendTo(results)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		results = catalog.Merge(results, catalog.BySeeds)
		if !o.asJSON {
			fmt.Print(searchSummary(results))
			return nil
		}
		return json.NewEncoder(os.Stdout).Encode(results)
	}
	c, err := o.attach(ctx)
	if err != nil {
		return err
	}
	defer c.Close()

	ctx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	if o.action == "start" || o.action == "list" {
		var snapshot dm.Snapshot
		if o.action == "start" {
			snapshot, err = c.DownloadView(ctx, "")
		} else {
			snapshot, err = c.Downloads(ctx)
		}
		if err != nil {
			return err
		}
		if !o.asJSON {
			fmt.Print(downloadSummary(snapshot))
			return nil
		}
		return json.NewEncoder(os.Stdout).Encode(snapshot)
	}
	req := dm.Request{Confirm: o.confirm, Destinations: o.routes, Action: o.action, ID: o.arg, Folder: o.folder, Peers: o.peers}
	if o.action == "add" {
		req.Source, req.ID = o.arg, ""
		if !catalog.Direct(o.arg) {
			req.Source, err = filepath.Abs(o.arg)
			if err != nil {
				return err
			}
		}
	}
	if req.Action == "retry" {
		req.Action = "resume"
	}
	id, err := c.Download(ctx, req)
	if err != nil {
		return err
	}
	if o.action == "stop" {
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		for {
			if _, err := os.Stat(control.SocketPath(o.stateDir())); os.IsNotExist(err) {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
			}
		}
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"action": o.action, "id": id})
}
