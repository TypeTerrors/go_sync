package cascade

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type peerSettingsPage struct {
	peer                      dm.Peer
	settings                  dm.PeerSettings
	seq, row, choice          int
	loading, applying, review bool
	problem, notice           string
	draft                     *dm.PeerEdit
	input                     *textinput.Model
	browser                   *peerFolderBrowser
}

type peerSettingsResult struct {
	peer     string
	seq      int
	settings dm.PeerSettings
	err      error
}

type peerSetting struct {
	kind, id, title, value, sender string
	editable                       bool
}

func (r peerSettingsPage) fields() []peerSetting {
	p := r.settings
	rows := []peerSetting{{kind: "mode", title: "Receiving mode", value: p.Mode, editable: p.CanChangeMode}}
	if p.YOLO {
		rows = append(rows, peerSetting{kind: "folder", title: "Default inbox", value: p.InboxPath, editable: true})
	}
	if len(p.Inboxes) > 0 {
		name := "Receiver default"
		for _, i := range p.Inboxes {
			if i.Selected {
				name = i.Label
			}
		}
		title := "Default inbox"
		if p.YOLO {
			title = "Saved inboxes"
		}
		rows = append(rows, peerSetting{kind: "inbox", title: title, value: name, editable: true})
	}
	for _, d := range p.Destinations {
		if d.Rename {
			rows = append(rows, peerSetting{kind: "rename", id: d.ID, title: "Destination label", value: d.Label, editable: true})
		}
		for _, s := range d.Senders {
			kind, value := "allow", "Blocked"
			if s.Allowed {
				kind, value = "revoke", "Allowed"
			}
			rows = append(rows, peerSetting{kind: kind, id: d.ID, title: d.Label, value: value, sender: s.Device, editable: true})
		}
	}
	return rows
}

func (m *model) openPeerSettings(p dm.Peer) tea.Cmd {
	m.page = pagePeerSettings
	m.remote = peerSettingsPage{peer: p, seq: m.remote.seq}
	return m.readPeerSettings()
}

func (m *model) closePeerSettings() {
	m.remote = peerSettingsPage{seq: m.remote.seq + 1}
	m.page = pagePeers
}

func (m *model) readPeerSettings() tea.Cmd {
	r := &m.remote
	p := r.peer
	for _, candidate := range m.snap.Peers {
		if candidate.ID == p.ID {
			p = candidate
			break
		}
	}
	*r = peerSettingsPage{peer: p, seq: r.seq}
	switch {
	case m.host.LocalOnly || m.host.Insecure || m.snap.LAN == "open" || m.host.LAN == "open":
		r.problem = "Peer settings require a private group on both devices."
	default:
		// Refresh can land between reconnection and the next UI poll.
		// Let the host check the current direct link for this exact ID.
		return m.sendPeerSettings(dm.SettingsRequest{Peer: p.ID})
	}
	return nil
}

func (m *model) sendPeerSettings(q dm.SettingsRequest) tea.Cmd {
	r := &m.remote
	r.seq++
	r.loading, r.applying = true, q.Edit != nil
	r.notice, r.problem = "", ""
	ctx, client, seq := m.ctx, m.client, r.seq
	return func() tea.Msg {
		result := peerSettingsResult{peer: q.Peer, seq: seq}
		c, ok := client.(dm.SettingsHost)
		if !ok {
			result.err = errors.New("Update this host to manage peer settings.")
			return result
		}
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		result.settings, result.err = c.PeerSettings(ctx, q)
		if q.Edit != nil && ctx.Err() != nil {
			result.err = errors.New("Result unknown · refresh before trying again.")
		}
		return result
	}
}

func (m *model) handlePeerSettings(msg peerSettingsResult) tea.Cmd {
	r := &m.remote
	if m.page != pagePeerSettings || r.seq != msg.seq || msg.peer != r.peer.ID || !r.loading {
		return nil
	}
	applying, b, edit := r.applying, r.browser, r.draft
	oldRev := r.settings.Revision
	if b != nil && !applying && msg.err == nil {
		p := msg.settings
		if p.YOLO && p.Receiver == r.peer.ID && p.Revision == oldRev && p.Folder != nil && p.Folder.Path == b.active().query.Path {
			r.loading = false
			b.page = p.Folder
			return m.showPeerFolder()
		}
		msg.err = errors.New("Folder changed · refresh the receiver.")
	}
	*r = peerSettingsPage{seq: r.seq, peer: r.peer, row: r.row}
	switch {
	case msg.err != nil:
		r.problem = msg.err.Error()
		if b != nil && b.created != "" {
			r.problem = "Inbox created. Folder refresh failed. " + r.problem
		}
	case msg.settings.Receiver != r.peer.ID || msg.settings.Revision == "" || applying && oldRev == msg.settings.Revision:
		r.problem = "Result unknown · refresh and verify the receiver."
	default:
		r.settings = msg.settings
		r.row = min(r.row, len(r.fields())-1)
		if applying && b != nil && edit != nil && edit.Kind == "mkdir" {
			if !r.settings.YOLO || r.settings.InboxPath != edit.Value {
				r.problem = "Result unknown · refresh and verify the receiver."
				return nil
			}
			return m.refreshAfterCreate(b)
		}
		if applying {
			r.notice = "Applied on " + r.peer.Name
		}
	}
	return nil
}

var receivingModes = []string{"automatic", "manual", "off"}

func (r *peerSettingsPage) startEdit(width int) tea.Cmd {
	f := r.fields()[r.row]
	if !f.editable {
		r.notice = "Read only · the receiver controls this setting."
		return nil
	}
	r.draft = &dm.PeerEdit{Kind: f.kind, ID: f.id}
	r.choice = 0
	switch f.kind {
	case "mode":
		r.choice = max(0, slices.Index(receivingModes, f.value))
	case "inbox":
		r.choice = max(0, slices.IndexFunc(r.settings.Inboxes, func(i dm.InboxOption) bool { return i.Selected }))
	case "rename":
		in := textinput.New()
		in.Width = max(8, width-10)
		in.CharLimit = 40
		in.KeyMap.Paste.SetEnabled(false)
		in.SetValue(f.value)
		in.CursorEnd()
		r.input = &in
		return in.Focus()
	case "allow", "revoke":
		r.draft.Value = f.sender
		r.review = true
	}
	return nil
}

func (r *peerSettingsPage) reviewEdit() {
	e := r.draft
	f := r.fields()[r.row]
	switch e.Kind {
	case "mode":
		e.Value = receivingModes[r.choice]
	case "inbox":
		i := r.settings.Inboxes[r.choice]
		if !i.Available {
			r.notice = "Unavailable · the owner must check this folder."
			return
		}
		if i.Selected {
			r.notice = "Already selected."
			return
		}
		e.ID = i.ID
	case "rename":
		e.Value = strings.TrimSpace(r.input.Value())
		if e.Value == "" || strings.ContainsAny(e.Value, "/\\") {
			r.notice = "Enter a label without slashes."
			return
		}
	}
	if e.Kind != "inbox" && e.Value == f.value {
		r.notice = "Choose a different value to review."
		return
	}
	r.review = true
}

func (m *model) peerSettingsKey(k tea.KeyMsg) tea.Cmd {
	key := k.String()
	r := &m.remote
	if r.applying {
		return nil
	}
	r.notice = ""
	if r.browser != nil {
		return m.peerFolderKey(k)
	}
	if key == "esc" {
		switch {
		case r.review && r.draft.Kind != "allow" && r.draft.Kind != "revoke":
			r.review = false
		case r.draft != nil:
			r.draft, r.input, r.review = nil, nil, false
		default:
			m.closePeerSettings()
		}
		return nil
	}
	if r.loading || m.width < 72 || m.height < 20 {
		return nil
	}
	if r.review {
		if key == "a" {
			edit := *r.draft
			return m.sendPeerSettings(dm.SettingsRequest{Peer: r.peer.ID, Revision: r.settings.Revision, Edit: &edit})
		}
		return nil
	}
	if r.draft == nil {
		if key == "r" {
			return m.readPeerSettings()
		}
		if r.problem != "" {
			return nil
		}
		switch key {
		case "up", "down":
			n := len(r.fields())
			r.row = (r.row + step(key) + n) % n
		case "enter", "right":
			if r.fields()[r.row].kind == "folder" {
				r.browser = &peerFolderBrowser{}
				return m.openPeerFolder(dm.FolderQuery{})
			}
			return r.startEdit(m.width)
		}
		return nil
	}
	if key == "enter" {
		r.reviewEdit()
		return nil
	}
	if r.input != nil {
		var cmd tea.Cmd
		*r.input, cmd = r.input.Update(k)
		return cmd
	}
	if key == "up" || key == "down" {
		n := len(receivingModes)
		if r.draft.Kind == "inbox" {
			n = len(r.settings.Inboxes)
		}
		r.choice = (r.choice + step(key) + n) % n
	}
	return nil
}
