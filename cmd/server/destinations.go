package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/mattn/go-isatty"
)

const destinationsUsage = `gosync destinations list [--peer DEVICE]
gosync destinations mode automatic|manual|off
gosync destinations default DIR
gosync destinations add LABEL DIR [--sender DEVICE] [--show-path]
gosync destinations rename ID LABEL
gosync destinations allow|revoke ID --sender DEVICE
gosync destinations display ID --show-path=true|false
gosync destinations remove ID
gosync destinations remember DEVICE ID@REVISION
gosync destinations reset DEVICE

Listing requires a running peer and never starts one.
Use full IDs. Repeat --sender for multiple trusted devices. New locations
are private unless granted. Removing one leaves all files on disk.
Append --profile DIR, --config FILE or --state-dir DIR to select a host.
Use --json for machine-readable output (automatic when piped).
`

func (o *downloadOptions) destination(value string) error {
	receiver, ref, _ := strings.Cut(value, "=")
	id, version, _ := strings.Cut(ref, "@")
	rev, err := strconv.ParseUint(version, 10, 64)
	useDefault := ref == "default" && (o.action == "move" || o.action == "add")
	if !useDefault && (err != nil || rev == 0) {
		return errors.New("use DEVICE=ID@REVISION from gosync destinations list --peer DEVICE")
	}
	tokens := []string{receiver}
	if useDefault {
		id, rev = "", 0
	} else {
		tokens = append(tokens, id)
	}
	for _, token := range tokens {
		if _, err := hex.DecodeString(token); err != nil || len(token) != 32 || token != strings.ToLower(token) {
			return errors.New("expected a full device ID and destination ID")
		}
	}
	if o.routes == nil {
		o.routes = map[string]dm.Choice{}
	}
	if _, ok := o.routes[receiver]; ok {
		return errors.New("select only one destination per receiver")
	}
	o.routes[receiver] = dm.Choice{ID: id, Revision: rev}
	return nil
}

func destinationsCommand(args []string) error {
	if len(args) == 0 || helpRequested(args[0]) {
		fmt.Print(destinationsUsage)
		return nil
	}
	req := dm.DestinationRequest{Action: args[0]}
	args = args[1:]
	var positionals []*string
	switch req.Action {
	case "list":
	case "remember":
		positionals = []*string{&req.Peer, &req.ID}
	case "reset":
		positionals = []*string{&req.Peer}
	case "mode":
		positionals = []*string{&req.Mode}
	case "default":
		positionals = []*string{&req.Path}
	case "add":
		positionals = []*string{&req.Label, &req.Path}
	case "remove", "allow", "revoke", "display":
		positionals = []*string{&req.ID}
	case "rename":
		positionals = []*string{&req.ID, &req.Label}
	default:
		return errors.New("unknown command, see gosync destinations --help")
	}
	for _, arg := range positionals {
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			return errors.New(destinationsUsage)
		}
		*arg, args = args[0], args[1:]
	}
	if req.Action == "remember" {
		var o downloadOptions
		if err := o.destination(req.Peer + "=" + req.ID); err != nil {
			return err
		}
		d := o.routes[req.Peer]
		req.ID, req.Revision = d.ID, d.Revision
	}
	fs := flag.NewFlagSet("destinations "+req.Action, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(fs.Output(), destinationsUsage) }
	var options []string
	for _, name := range []string{"profile", "config", "state-dir"} {
		fs.Func(name, "", func(s string) error { options = append(options, "--"+name+"="+s); return nil })
	}
	asJSON := fs.Bool("json", !isatty.IsTerminal(os.Stdout.Fd()), "Print JSON")
	if req.Action == "add" || req.Action == "display" {
		fs.BoolVar(&req.ShowPath, "show-path", false, "Share a folder hint with allowed senders")
	}
	if req.Action == "add" || req.Action == "allow" || req.Action == "revoke" {
		fs.Var((*peerFlags)(&req.Senders), "sender", "Trusted sender ID")
	}
	if req.Action == "list" {
		fs.StringVar(&req.Peer, "peer", "", "Direct receiver ID")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected argument, see gosync destinations --help")
	}
	if req.Action == "display" {
		var specified bool
		fs.Visit(func(f *flag.Flag) { specified = specified || f.Name == "show-path" })
		if !specified {
			return errors.New("specify --show-path=true or --show-path=false")
		}
	}
	if req.Path != "" {
		if slices.Contains(strings.Split(filepath.ToSlash(req.Path), "/"), "..") {
			return errors.New("choose a folder without parent traversal")
		}
		path, err := filepath.Abs(req.Path)
		if err != nil {
			return err
		}
		req.Path = path
	}
	o, err := parseDownloadOptions(append([]string{"list"}, options...))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err = o.resolve(ctx); err != nil {
		return err
	}
	if req.Action != "list" {
		// Only the connection flags are shared with downloads list. Preserve
		// standalone startup for scripts that change receiving preferences.
		o.action = "destinations"
	}
	c, err := o.attach(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	b, err := c.Destinations(ctx, req)
	if err != nil {
		return err
	}
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(b)
	}
	fmt.Printf("%s  ·  Receiving %s\n", catalog.Clean(b.Device.Name), b.Device.Mode)
	for _, peer := range slices.Sorted(maps.Keys(b.Preferences)) {
		d := b.Preferences[peer]
		fmt.Printf("  Remembered for %s  ·  %s  ·  %s@%d\n", peer, catalog.Clean(d.Label), d.ID, d.Revision)
	}
	if req.Action == "reset" {
		fmt.Println("  Future downloads will use the receiver’s inbox.")
	}
	for _, d := range append([]dm.Destination{b.Default}, b.Entries...) {
		fmt.Printf("  %s  %s", catalog.Clean(d.Label), catalog.Clean(d.Path))
		if !d.Available {
			fmt.Printf("  ·  %s", catalog.Clean(d.Issue))
		}
		fmt.Println()
		if d.ID != "" {
			fmt.Printf("    %s  ·  revision %d", d.ID, d.Revision)
			if req.Peer == "" {
				if d.Managed {
					fmt.Print("  ·  Service configuration")
				}
				if d.AllOrigins {
					fmt.Print("  ·  All origins")
				} else {
					fmt.Printf("  ·  %d sender", len(d.Senders))
					if len(d.Senders) != 1 {
						fmt.Print("s")
					}
				}
			}
			fmt.Println()
			for _, id := range d.Senders {
				fmt.Println("      " + id)
			}
		}
	}
	return nil
}
