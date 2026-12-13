//go:build desktop && (linux || darwin)

package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/ncruces/zenity"
)

func (a *App) choose(title, prompt string, items []string) (int, error) {
	s, err := zenity.List(prompt, items, append(a.options(title), zenity.Width(510), zenity.Height(340), zenity.DisallowEmpty())...)
	if err != nil {
		return -1, err
	}
	i := slices.Index(items, s)
	if i < 0 {
		return -1, zenity.ErrCanceled
	}
	return i, nil
}

// Resolve through the same authenticated, private socket as Search &
// Download. All path selection runs here, on the receiving computer.
func (a *App) destinations(ctx context.Context) error {
	_, cfg := a.selection()
	host, err := a.readPeer(ctx, cfg)
	if err != nil {
		return fmt.Errorf("start this peer to change download locations: %w", err)
	}
	c := control.NewClient(control.SocketPath(cfg.StateDir))
	defer c.Close()
	request := func(req dm.DestinationRequest) (dm.DestinationBook, error) {
		call, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		return c.Destinations(call, req)
	}
	book, err := request(dm.DestinationRequest{Action: "list"})
	if err != nil {
		return err
	}
	items := []string{"Add a destination…", "Choose default inbox…", "Change receiving mode…"}
	for _, d := range book.Entries {
		row := "Edit   ·   " + d.Label
		if d.Managed {
			row = "Service settings   ·   " + d.Label
		}
		if !d.Available {
			row += "   ·   Unavailable"
		}
		items = append(items, row)
	}
	prompt := fmt.Sprintf("%s   ·   Receiving %s\nDefault inbox   %s", catalog.Clean(book.Device.Name), book.Device.Mode, catalog.Clean(book.Default.Path))
	i, err := a.choose("Download destinations", prompt, items)
	if err != nil {
		return err
	}
	var req dm.DestinationRequest
	switch i {
	case 0, 1:
		req.Action = "default"
		req.Path, err = zenity.SelectFile(append(a.options("Choose a download folder"), zenity.Directory())...)
		if err != nil {
			return err
		}
		if info, err := os.Stat(req.Path); err != nil || !info.IsDir() {
			return errors.New("select an existing folder on this device")
		}
		if i == 0 {
			req.Action = "add"
			req.Label, err = zenity.Entry("Name this location. Only you can see it until you grant access.", a.options("Name destination")...)
		}
	case 2:
		if book.Private {
			return errors.New("join a secure group to receive downloads")
		}
		mode, err := a.choose("Receiving", "This affects new downloads. Folder transfers have separate settings.", []string{"Automatic · receive verified chunks", "Manual · ask before copying", "Off · skip new copies"})
		if err != nil {
			return err
		}
		req.Action = "mode"
		req.Mode = []string{"automatic", "manual", "off"}[mode]
	default:
		d := book.Entries[i-3]
		if d.Managed {
			access := fmt.Sprintf("%d allowed origins", len(d.Senders))
			if d.AllOrigins {
				access = "All origins"
			}
			return a.showMessage(d.Label, catalog.Clean(d.Path)+"\n"+access+"\nEdit this destination in the service configuration.", false)
		}
		req, err = a.editDestination(d, host.Downloads.Peers)
	}
	if err != nil {
		return err
	}
	current, err := a.readPeer(ctx, cfg)
	if err != nil {
		return fmt.Errorf("could not verify the peer before saving: %w", err)
	}
	if current.Downloads.Device.ID != book.Device.ID {
		return errors.New("peer changed while editing, open Settings again")
	}
	saved, err := request(req)
	if err != nil {
		return err
	}
	summary := fmt.Sprintf("Receiving %s on %s\nDefault inbox   %s", saved.Device.Mode, catalog.Clean(saved.Device.Name), catalog.Clean(saved.Default.Path))
	for _, d := range saved.Entries {
		if d.ID == req.ID || req.Action == "add" && d.Path == req.Path {
			summary += fmt.Sprintf("\n\n%s   ·   %d allowed senders\n%s", d.Label, len(d.Senders), catalog.Clean(d.Path))
			if d.ShowPath {
				summary += "\nFolder hint shared with allowed senders"
			}
		}
	}
	if req.Action == "remove" {
		summary += "\nFiles remain on disk."
	}
	return a.showMessage("Download settings saved", summary, false)
}

func (a *App) editDestination(d dm.Destination, peers []dm.Peer) (dm.DestinationRequest, error) {
	req := dm.DestinationRequest{ID: d.ID, Revision: d.Revision}
	visibility := "Share a folder hint with allowed senders"
	if d.ShowPath {
		visibility = "Hide folder hint"
	}
	i, err := a.choose("Edit destination", d.Label+"\n"+catalog.Clean(d.Path), []string{"Manage trusted senders…", "Rename…", visibility, "Remove destination…"})
	if err != nil {
		return req, err
	}
	switch i {
	case 0:
		var labels, ids []string
		for _, p := range peers {
			if p.Online && !slices.Contains(d.Senders, p.ID) {
				ids = append(ids, p.ID)
				labels = append(labels, "Allow   "+catalog.Clean(p.Name)+"   ·   "+p.ID)
			}
		}
		for _, id := range d.Senders {
			name := "Offline"
			for _, p := range peers {
				if p.ID == id {
					name = catalog.Clean(p.Name)
					break
				}
			}
			ids = append(ids, id)
			labels = append(labels, "Revoke   "+name+"   ·   "+id)
		}
		if len(labels) == 0 {
			return req, errors.New("connect a trusted sender first")
		}
		chosen, err := a.choose("Trusted senders", "Choose a device for "+d.Label, labels)
		if err != nil {
			return req, err
		}
		req.Action = "allow"
		req.Senders = []string{ids[chosen]}
		if slices.Contains(d.Senders, ids[chosen]) {
			req.Action = "revoke"
		}
	case 1:
		req.Action = "rename"
		req.Label, err = zenity.Entry("Choose a new label for this folder.", append(a.options("Rename destination"), zenity.EntryText(d.Label))...)
	case 2:
		req.Action, req.ShowPath = "display", !d.ShowPath
	case 3:
		req.Action = "remove"
		err = a.question("Remove destination?", "Stop offering "+d.Label+" to senders? Existing files stay in place.")
	}
	return req, err
}
