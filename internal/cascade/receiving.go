package cascade

import (
	"context"
	"errors"
	"slices"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type receivingPage struct {
	book       dm.DestinationBook
	selected   string
	form       string
	feedback   string
	selection  int
	senders    []dm.Peer
	field      textinput.Model
	path       string
	picker     *filepicker.Model
	pending    string
	listError  error
	policyOnly bool
	sequence   int
}

type receivingResult struct {
	sequence int
	request  dm.DestinationRequest
	book     dm.DestinationBook
	err      error
}

func destinations(ctx context.Context, c Client, request dm.DestinationRequest) (dm.DestinationBook, error) {
	client, ok := c.(dm.DestinationHost)
	if !ok {
		return dm.DestinationBook{}, errors.New("update this host to manage destinations")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return client.Destinations(ctx, request)
}

func (m *model) openReceiving(policy bool) tea.Cmd {
	m.page = pageReceiving
	m.receiving = receivingPage{policyOnly: policy, sequence: m.receiving.sequence}
	return m.receiveEdit(dm.DestinationRequest{Action: "list"})
}

func (m *model) receiveEdit(req dm.DestinationRequest) tea.Cmd {
	r := &m.receiving
	r.pending = req.Action
	r.listError = nil
	r.feedback = ""
	r.sequence++
	ctx, c, seq := m.ctx, m.client, r.sequence
	return func() tea.Msg {
		b, err := destinations(ctx, c, req)
		return receivingResult{seq, req, b, err}
	}
}

func (m *model) receiveResult(msg receivingResult) tea.Cmd {
	r := &m.receiving
	if msg.sequence != r.sequence || msg.request.Action != r.pending {
		return nil
	}
	r.pending = ""
	if msg.err != nil {
		if msg.request.Action == "list" {
			r.listError = msg.err
		} else {
			r.feedback = msg.err.Error()
		}
		return nil
	}
	r.book = msg.book
	r.form = ""
	switch msg.request.Action {
	case "list":
		if r.policyOnly {
			r.choosePolicy()
		}
	case "add":
		r.selected = r.book.Entries[len(r.book.Entries)-1].ID
		r.feedback = "Destination added · Enter to choose trusted senders"
	case "remove":
		r.selected = ""
		r.feedback = "Destination removed · files kept"
	case "mode":
		m.snap.Device.Mode = r.book.Device.Mode
		r.feedback = "New downloads use the updated policy"
		if r.policyOnly && m.page == pageReceiving {
			m.page = pageSettings
			return m.readHost
		}
	case "default":
		r.selected = ""
		r.feedback = "Default inbox saved for future jobs"
	case "allow", "revoke":
		r.form = "senders"
		r.feedback = "Sender permissions saved"
	case "display":
		r.feedback = "Folder hint updated"
	case "rename":
		r.feedback = "Name saved · existing jobs keep their folders"
	}
	return nil
}

var policies = []string{"automatic", "manual", "off"}
var policyNames = []string{"Automatic", "Manual", "Off"}

const privateReceiving = "Receiving is off for local-only downloads."

func (r *receivingPage) choosePolicy() {
	if r.book.Private {
		r.feedback = "You can still change where this device saves its own downloads."
		return
	}
	i := slices.Index(policies, r.book.Device.Mode)
	if i < 0 {
		r.listError = errors.New("unknown receiving policy")
		return
	}
	r.form, r.selection = "mode", i
}

func (r receivingPage) row() int {
	return 1 + slices.IndexFunc(r.book.Entries, func(d dm.Destination) bool { return d.ID == r.selected })
}

func (r receivingPage) selectedLocation() dm.Destination {
	if i := r.row(); i > 0 {
		return r.book.Entries[i-1]
	}
	return r.book.Default
}

func (r *receivingPage) labelInput(kind, value string) tea.Cmd {
	r.form = kind
	r.field = textinput.New()
	r.field.CharLimit = 40
	r.field.Width = 42
	r.field.Prompt = "  › "
	r.field.Placeholder = "Media"
	r.field.SetValue(value)
	r.field.CursorEnd()
	return r.field.Focus()
}

func (m *model) receiveUpdate(msg tea.Msg) tea.Cmd {
	k, isKey := msg.(tea.KeyMsg)
	key := k.String()
	r := &m.receiving
	if r.pending == "list" || r.listError != nil || r.policyOnly && r.book.Private {
		switch key {
		case "esc":
			r.sequence++ // Ignore a late response after leaving the page.
			m.page = pageSettings
			return m.readHost
		case "r":
			if r.listError != nil {
				return m.receiveEdit(dm.DestinationRequest{Action: "list"})
			}
		}
		return nil
	}
	if r.pending != "" {
		return nil
	}
	if isKey {
		r.feedback = ""
	}
	if r.picker != nil {
		if key == "esc" {
			r.picker = nil
			r.form = ""
			return nil
		}
		fp, cmd := r.picker.Update(msg)
		r.picker = &fp
		ok, path := fp.DidSelectFile(msg)
		if key == "ctrl+d" {
			ok, path = true, fp.CurrentDirectory
		}
		if !ok {
			return cmd
		}
		r.picker = nil
		r.path = path
		if r.form == "default" {
			r.form = ""
			return m.receiveEdit(dm.DestinationRequest{Action: "default", Path: path})
		}
		return r.labelInput("add", "")
	}
	d := r.selectedLocation()
	req := dm.DestinationRequest{ID: d.ID, Revision: d.Revision}
	if key == "esc" {
		if r.form == "" || r.policyOnly {
			m.page = pageSettings
			return m.readHost
		}
		r.form = ""
		return nil
	}
	switch r.form {
	case "add", "rename":
		if key == "enter" {
			req.Action, req.Label = r.form, r.field.Value()
			if r.form == "add" {
				req.ID, req.Revision, req.Path = "", 0, r.path
			}
			return m.receiveEdit(req)
		}
		var cmd tea.Cmd
		r.field, cmd = r.field.Update(msg)
		return cmd
	case "remove":
		if key == "y" {
			req.Action = "remove"
			return m.receiveEdit(req)
		}
		return nil
	case "mode":
		switch key {
		case "up", "down":
			r.selection = (r.selection + step(key) + len(policies)) % len(policies)
		case "enter":
			return m.receiveEdit(dm.DestinationRequest{Action: "mode", Mode: policies[r.selection]})
		}
		return nil
	case "senders":
		if len(r.senders) == 0 {
			return nil
		}
		switch key {
		case "up", "down":
			r.selection = (r.selection + step(key) + len(r.senders)) % len(r.senders)
		case " ":
			p := r.senders[r.selection]
			req.Senders = []string{p.ID}
			req.Action = "allow"
			if slices.Contains(d.Senders, p.ID) {
				req.Action = "revoke"
			} else if !p.Online {
				r.feedback = "Reconnect this sender first"
				return nil
			}
			return m.receiveEdit(req)
		}
		return nil
	}
	if d.Managed && (key == "enter" || key == "n" || key == "p" || key == "x") {
		r.feedback = "Edit this destination in the service configuration."
		return nil
	}
	switch key {
	case "r":
		return m.receiveEdit(dm.DestinationRequest{Action: "list"})
	case "up", "down":
		i := (r.row() + step(key) + 1 + len(r.book.Entries)) % (1 + len(r.book.Entries))
		r.selected = ""
		if i > 0 {
			r.selected = r.book.Entries[i-1].ID
		}
	case "m":
		r.choosePolicy()
	case "a", "d", "enter":
		if key == "enter" && d.ID != "" {
			r.form = "senders"
			r.selection = 0
			// Freeze the rows while editing. A discovery event must not
			// change which authenticated identity gets the next keystroke.
			r.senders = slices.Clone(m.snap.Peers)
			for _, id := range d.Senders {
				if !slices.ContainsFunc(r.senders, func(p dm.Peer) bool { return p.ID == id }) {
					r.senders = append(r.senders, dm.Peer{ID: id, Name: "Offline"})
				}
			}
			return nil
		}
		r.form = "default"
		if key == "a" {
			r.form = "add"
		}
		r.picker = newPicker(m.height, true)
		return r.picker.Init()
	case "n":
		if d.ID != "" {
			return r.labelInput("rename", d.Label)
		}
	case "p":
		if d.ID != "" {
			req.Action = "display"
			req.ShowPath = !d.ShowPath
			return m.receiveEdit(req)
		}
	case "x":
		if d.ID != "" {
			r.form = "remove"
		}
	}
	return nil
}

func selectLine(row string, selected bool, w int) string {
	if selected {
		return label(highlight, mint, pad(row, w))
	}
	return dim(row)
}

func (m model) receivingView(body []string) string {
	w, n := m.width, len(body)
	r := m.receiving
	d := r.selectedLocation()
	body[0] = hot("  Settings   /   Destinations")
	if r.policyOnly || r.form == "mode" {
		body[0] = hot("  Settings   /   Receiving")
	}
	if r.pending == "list" {
		body[2] = dim("  Reading peer settings…")
		return hints("Esc", "Back")
	}
	if r.listError != nil {
		body[2] = hot("  Could not load receiving settings")
		body[4] = dim("  " + clean(r.listError.Error(), w-3))
		return hints("r", "Retry", "Esc", "Back")
	}
	if r.policyOnly && r.book.Private {
		body[2] = dim("  " + privateReceiving)
		return hints("Esc", "Back")
	}
	if r.pending != "" {
		body[n-1] = dim("  Saving…")
	} else if r.feedback != "" {
		body[n-1] = hot("  " + clean(r.feedback, w-3))
	}
	if r.picker != nil {
		title := "Set default inbox"
		if r.form == "add" {
			title = "Add a destination"
		}
		body[0] = hot("  " + title)
		pickerView(body[2:], r.picker, w)
		return folderHints()
	}
	switch r.form {
	case "add", "rename":
		body[3] = strong(text, "  Name this destination")
		path := r.path
		if r.form == "rename" {
			path = d.Path
		}
		body[4] = dim("  " + clean(path, w-4))
		body[7] = r.field.View()
		body[10] = dim("  Senders can only request locations you share with them.")
		return hints("Enter", "Save name", "Esc", "Cancel")
	case "mode":
		body[2] = strong(text, "  New download offers")
		descriptions := []string{"Receive verified chunks as they arrive", "Review each offer and choose where to save it", "Keep current jobs and ignore new offers"}
		for i, title := range policyNames {
			body[4+i*2] = selectLine(pad("  "+title, 16)+descriptions[i], i == r.selection, w)
		}
		body[11] = dim("  Current transfers keep running. You can still download here.")
		return hints("↑↓", "Policy", "Enter", "Apply", "Esc", "Cancel")
	case "remove":
		body[3] = hot("  Remove " + clean(d.Label, w-14) + "?")
		body[5] = dim("  Existing copies and files on disk stay in place.")
		return hints("y", "Remove", "Esc", "Keep")
	case "senders":
		body[2] = strong(text, "  Trusted senders   /   "+clean(d.Label, w-26))
		body[3] = dim("  Only checked devices can request this location.")
		from := max(0, r.selection-(n-9))
		if len(r.senders) == 0 {
			body[6] = dim("  No direct peers available. Open GoSync on another device.")
			if r.book.Private {
				body[6] = dim("  " + privateReceiving)
			}
			return hints("Esc", "Back")
		}
		for i := from; i < min(len(r.senders), from+n-8); i++ {
			p := r.senders[i]
			mark := "[ ]"
			if slices.Contains(d.Senders, p.ID) {
				mark = "[✓]"
			}
			row := "  " + mark + "  " + pad(clean(p.Name, 23), 27) + p.ID
			body[5+i-from] = selectLine(row, i == r.selection, w)
		}
		return hints("↑↓", "Sender", "Space", "Grant or revoke", "Esc", "Back")
	}
	if r.book.Private {
		body[2] = dim("  " + privateReceiving)
	} else if i := slices.Index(policies, r.book.Device.Mode); i >= 0 {
		body[2] = dim("  New downloads    ") + strong(text, policyNames[i]) + dim("   ·   m Change")
	} else {
		body[2] = dim("  Receiving policy unavailable")
	}
	body[4] = hot("  Destinations")
	items := append([]dm.Destination{r.book.Default}, r.book.Entries...)
	start := max(0, r.row()-(n-13))
	for i := start; i < min(len(items), start+n-12); i++ {
		item := items[i]
		note := quantity(len(item.Senders), "sender")
		if i == 0 {
			note = "Future jobs"
		} else if item.AllOrigins {
			note = "All origins"
		} else if len(item.Senders) == 0 {
			note = "Private"
		}
		if !item.Available {
			note = "Unavailable"
		}
		hint := ""
		if item.Managed {
			hint = "Service settings"
		} else if item.ShowPath {
			hint = "Folder hint shared"
		}
		row := pad("  "+clean(item.Label, 26), 31) + pad(note, 18) + hint
		body[5+i-start] = selectLine(row, i == r.row(), w)
	}
	body[n-6] = rule(w)
	body[n-5] = strong(text, "  "+clean(d.Path, w-4))
	if d.Issue != "" {
		body[n-4] = hot("  " + clean(d.Issue, w-4))
	}
	if d.Managed {
		body[n-3] = dim("  Edit this destination in the service configuration.")
		return hints("↑↓", "Choose", "a", "Add", "d", "Inbox", "r", "Refresh", "Esc", "Back")
	}
	if d.ID != "" {
		body[n-3] = hints("  n", "Rename", "p", "Toggle folder hint", "x", "Remove")
	} else {
		body[n-3] = dim("  Changing this inbox leaves existing jobs in place.")
	}
	return hints("↑↓", "Choose", "a", "Add", "d", "Inbox", "Enter", "Edit", "r", "Refresh", "Esc", "Back")
}
