package cascade

import (
	"strings"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/charmbracelet/x/ansi"
)

func (m model) peerSettingsView(body []string) string {
	r := m.remote
	w, n := m.width, len(body)
	body[0] = hot("  Peers   /   " + clean(r.peer.Name, 25) + "   /   Settings")
	body[1] = dim("  Receiver   ") + clean(r.peer.ID, w-15)
	body[2], body[n-4] = rule(w), rule(w)
	if r.loading {
		body[5] = dim("  Reading allowed settings from the receiver…")
		if r.browser != nil {
			body[5] = dim("  Opening folders on the receiver…")
			if r.browser.created != "" {
				body[5] = dim("  Inbox created. Refreshing the parent folder…")
			}
		}
		if r.applying {
			body[5] = hot("  Applying on the receiver…")
			return dim("Waiting for the receiver to confirm the change.")
		}
		return hints("Esc", "Back")
	}
	if r.problem != "" {
		body[4] = hot("  Settings unavailable")
		copy(body[6:n-5], strings.Split(ansi.Wordwrap("  "+clean(r.problem, 220), w-4, ""), "\n"))
		body[n-3] = dim("  The owner can check local grants with gosync peer admin list.")
		switch {
		case m.snap.LAN == "yolo" || m.host.LAN == "yolo":
			body[n-3] = dim("  Check the receiver and refresh before making another change.")
		case m.host.LocalOnly || m.host.Insecure || m.snap.LAN == "open" || m.host.LAN == "open":
			body[n-3] = dim("  Use a private group for shared settings.")
			fallthrough
		case strings.HasPrefix(r.problem, "access refused"):
			body[n-2] = dim("  For shared controls, use gosync --setup → Cascade → YOLO on both.")
		}
		return hints("r", "Refresh", "Esc", "Back to Peers")
	}
	fields := r.fields()
	f := fields[r.row]
	if r.notice != "" {
		body[n-2] = hot("  " + clean(r.notice, w-4))
		if strings.HasPrefix(r.notice, "Applied on ") {
			body[n-2] = strong(mint, "  ✓ "+clean(r.notice, w-6))
		}
	}
	if r.browser != nil {
		return m.peerFolderView(body)
	}
	if r.review {
		// A label is limited to 40 characters, but can occupy 80 columns.
		// Show the entire value before authorizing a remote write.
		for i, line := range strings.Split(ansi.Hardwrap("  Review change   ·   "+catalog.Clean(f.title), w-2, true), "\n") {
			body[3+i] = hot(line)
		}
		write := func(row int, label, value string, highlight bool) int {
			for i, line := range strings.Split(ansi.Hardwrap(catalog.Clean(value), w-15, true), "\n") {
				if highlight {
					line = strong(mint, line)
				}
				if i > 0 {
					label = ""
				}
				body[row] = dim(pad(label, 13)) + line
				row++
			}
			return row
		}
		row := write(5, "  Current", f.value, false)
		next := r.draft.Value
		switch r.draft.Kind {
		case "mode":
			body[9] = dim("  Applies to future offers. Existing files stay in place.")
		case "inbox":
			next = r.settings.Inboxes[r.choice].Label
			body[9] = dim("  New downloads and incoming copies use this default folder.")
			body[10] = dim("  Existing files and active transfers stay in place.")
		case "rename":
			body[9] = dim("  The folder stays in place. Senders may need to choose again.")
		case "allow", "revoke":
			next = "Allowed"
			if r.draft.Kind == "revoke" {
				next = "Blocked"
			}
			body[8] = dim("  Sender     ") + clean(f.sender, w-15)
			body[10] = dim("  Only this sender and destination are affected.")
		}
		write(row, "  New", next, true)
		body[n-3] = dim("  Apply sends one change to this receiver.")
		return hints("a", "Apply", "Esc", "Back")
	}
	if r.input != nil {
		body[4] = hot("  New destination label")
		body[6] = "  " + r.input.View()
		body[8] = dim("  Use 1–40 characters. This does not rename the folder on disk.")
		return hints("Ctrl+U", "Clear", "Enter", "Review", "Esc", "Cancel")
	}
	limit := n - 9
	if r.draft != nil {
		body[3] = strong(text, "  "+f.title)
		options := receivingModes
		if r.draft.Kind == "inbox" {
			options = nil
			for _, i := range r.settings.Inboxes {
				line := clean(i.Label, w-26)
				if !i.Available {
					line += "  ·  unavailable"
				} else if i.Selected {
					line += "  ·  current"
				}
				options = append(options, line)
			}
			body[n-3] = dim("  Only inboxes approved locally on this receiver appear here.")
		} else {
			body[n-3] = dim("  " + []string{"Accept new copies automatically.", "Ask on the receiver before copying.", "Skip new offers. Peer settings remain available."}[r.choice])
		}
		start := max(0, r.choice-limit+1)
		for i := start; i < min(len(options), start+limit); i++ {
			body[5+i-start] = selectLine("    "+options[i], i == r.choice, w)
		}
		return hints("↑↓", "Choose", "Enter", "Review", "Esc", "Cancel")
	}
	body[3] = dim("  The receiver controls which settings you can change.")
	if r.settings.YOLO {
		body[3] = strong(mint, "  YOLO   ·   Everyone in this password group shares these controls.")
	}
	start := max(0, r.row-limit+1)
	for i := start; i < min(len(fields), start+limit); i++ {
		item := fields[i]
		prefix := "    "
		if i == r.row {
			prefix = "  › "
		}
		value := item.value
		if item.kind == "folder" && value == "" {
			value = "Path hidden by receiver"
		}
		if item.sender != "" {
			value += "   ·   " + clean(item.sender, 12)
		}
		if !item.editable {
			value += "   ·   Read only"
		}
		body[5+i-start] = selectLine(prefix+pad(clean(item.title, 24), 26)+clean(value, w-34), i == r.row, w)
	}
	switch f.kind {
	case "mode":
		body[n-3] = dim("  Choose automatic, manual or off for future copies.")
	case "folder":
		body[n-3] = dim("  Enter to browse folders on " + clean(r.peer.Name, w-36) + " and choose an inbox.")
		if r.notice == "" && f.value != "" {
			body[n-2] = dim("  Current   ") + folderTail(f.value, w-15)
		}
	case "inbox":
		body[n-3] = dim("  Choose an approved inbox for future downloads and copies.")
	case "rename":
		body[n-3] = dim("  Change the label senders see. The path stays private.")
		if r.settings.YOLO {
			body[n-3] = dim("  Change the label senders see. Sender access stays the same.")
		}
	case "allow", "revoke":
		body[n-3] = dim("  Sender   ") + clean(f.sender, w-14)
		if r.notice == "" {
			body[n-2] = dim("  Enter to review changing this sender's folder access.")
		}
	}
	if !f.editable {
		body[n-3] = dim("  Read only · the receiver controls this setting.")
	}
	return hints("↑↓", "Setting", "Enter", "Open", "r", "Refresh", "Esc", "Peers")
}
