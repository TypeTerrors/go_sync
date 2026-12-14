package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/mattn/go-isatty"
)

const adminUsage = `gosync peer admin list
gosync peer admin inbox-add LABEL EXISTING_DIRECTORY
gosync peer admin inbox-remove INBOX_ID
gosync peer admin grant DEVICE_ID --read-only
gosync peer admin grant DEVICE_ID [--mode] [--inbox INBOX_ID]
    [--rename DESTINATION_ID] [--access DESTINATION_ID=SENDER_ID]
gosync peer admin revoke DEVICE_ID

Run on the receiving service. Verify full device IDs before granting access.
A new grant replaces that device's previous permissions. Every grant can
read the receiving mode. Repeat --inbox, --rename or --access as needed.
Use gosync destinations list for destination IDs. Removing a grant or inbox
choice leaves existing files and applied settings intact.

Append --profile DIR or --json. These commands never start a peer.
Use Peers → Settings on the authorized computer to review and apply edits.
`

type adminOptions struct {
	req     dm.AdminRequest
	profile string
	json    bool
}

func parseAdmin(args []string) (adminOptions, error) {
	var o adminOptions
	if len(args) == 0 {
		return o, errors.New(adminUsage)
	}
	req := &o.req
	req.Action = args[0]
	args = args[1:]
	fs := flag.NewFlagSet("peer admin "+req.Action, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(fs.Output(), adminUsage) }
	fs.Func("profile", "Running service profile", func(p string) error {
		if p == "" || o.profile != "" {
			return errors.New("choose one running service profile")
		}
		o.profile = p
		return nil
	})
	fs.BoolVar(&o.json, "json", !isatty.IsTerminal(os.Stdout.Fd()), "Print JSON")
	var positions []*string
	var readOnly bool
	g := &req.Grant
	switch req.Action {
	case "list":
	case "inbox-add":
		positions = []*string{&req.Label, &req.Path}
	case "inbox-remove", "revoke":
		positions = []*string{&req.ID}
	case "grant":
		positions = []*string{&g.Device}
		fs.BoolVar(&readOnly, "read-only", false, "Read the receiving mode")
		fs.BoolVar(&g.Mode, "mode", false, "Change the receiving mode")
		fs.Var((*peerFlags)(&g.Inboxes), "inbox", "Select an approved inbox")
		fs.Var((*peerFlags)(&g.Rename), "rename", "Rename a local destination")
		fs.Func("access", "Manage one DESTINATION_ID=SENDER_ID pair", func(s string) error {
			dest, sender, ok := strings.Cut(s, "=")
			if !ok || dest == "" || sender == "" {
				return errors.New("use DESTINATION_ID=SENDER_ID")
			}
			g.Access = append(g.Access, dm.SenderPair{Destination: dest, Sender: sender})
			return nil
		})
	default:
		return o, errors.New("unknown administrator command, see gosync peer admin --help")
	}
	for _, p := range positions {
		if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
			return o, errors.New(adminUsage)
		}
		*p, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() != 0 {
		return o, errors.New("unexpected argument, see gosync peer admin --help")
	}
	if req.Action == "grant" {
		write := g.Mode || len(g.Inboxes)+len(g.Rename)+len(g.Access) > 0
		if write == readOnly {
			return o, errors.New("choose --read-only or specify the exact permissions to grant")
		}
	}
	return o, nil
}

func peerAdminCommand(args []string) error {
	if len(args) == 0 || helpRequested(args[0]) {
		fmt.Print(adminUsage)
		return nil
	}
	a, err := parseAdmin(args)
	if err != nil {
		return err
	}
	opts := []string{"list"} // attach for inspection only, never launch or promote
	if a.profile != "" {
		opts = append(opts, "--profile", a.profile)
	}
	o, err := parseDownloadOptions(opts)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = o.resolve(ctx); err != nil {
		return err
	}
	c, err := o.attach(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	b, err := c.Admin(ctx, a.req)
	if err != nil {
		return err
	}
	if a.json {
		return json.NewEncoder(os.Stdout).Encode(b)
	}
	fmt.Println("Receiver  " + b.Receiver)
	if b.YOLO {
		fmt.Println("  YOLO · Every group member can browse folders and change inboxes, labels and receiving mode.")
		fmt.Println("  Removing an individual grant leaves group access in place.")
	} else if len(b.Grants) == 0 {
		fmt.Println("  No administrators")
	}
	for _, g := range b.Grants {
		mode := "read mode"
		if g.Mode {
			mode = "read and change mode"
		}
		fmt.Printf("  %s  ·  %s\n", g.Device, mode)
		for _, id := range g.Inboxes {
			fmt.Println("    Select inbox  " + id)
		}
		for _, id := range g.Rename {
			fmt.Println("    Rename  " + id)
		}
		for _, pair := range g.Access {
			fmt.Printf("    Access  %s  ←  %s\n", pair.Destination, pair.Sender)
		}
	}
	if len(b.Inboxes) > 0 {
		fmt.Println("Approved inbox choices")
	}
	for _, d := range b.Inboxes {
		info := ""
		if !d.Available {
			info = "  ·  unavailable"
		}
		fmt.Printf("  %s  %s  %s%s\n", d.ID, catalog.Clean(d.Label), catalog.Clean(d.Path), info)
	}
	return nil
}
