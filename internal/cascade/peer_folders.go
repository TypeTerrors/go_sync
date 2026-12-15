package cascade

import (
	"path"
	"strings"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type peerFolderPosition struct {
	query dm.FolderQuery
	row   int
}

type peerFolderBrowser struct {
	trail  []peerFolderPosition
	page   *dm.FolderPage
	scroll int
	// A highlighted child needs its own receiver-issued token before review.
	reviewChild bool
}

func (b *peerFolderBrowser) active() *peerFolderPosition { return &b.trail[len(b.trail)-1] }

// The pinned first row selects the open folder, even when it has children.
// Starting places, protected roots and the existing inbox remain browsable.
func (r *peerSettingsPage) useFolderRow() bool {
	p := r.browser.page
	return p.Path != "" && p.SelectToken != "" && p.Path != r.settings.InboxPath
}

func (r *peerSettingsPage) reviewFolder() {
	p := r.browser.page
	switch {
	case p.Path == "" || p.SelectToken == "":
		r.notice = "Browse only · choose a writable folder owned by this peer."
	case p.Path == r.settings.InboxPath:
		r.notice = "Already the default inbox."
	default:
		r.draft = &dm.PeerEdit{Kind: "folder", ID: p.SelectToken, Value: p.Path}
		r.review, r.browser.scroll = true, 0
	}
}

func (m *model) openPeerFolder(q dm.FolderQuery) tea.Cmd {
	b := m.remote.browser
	b.trail = append(b.trail, peerFolderPosition{query: q})
	return m.readPeerFolder()
}

func (m *model) readPeerFolder() tea.Cmd {
	r := &m.remote
	q := r.browser.active().query
	return m.sendPeerSettings(dm.SettingsRequest{Peer: r.peer.ID, Revision: r.settings.Revision, Browse: &q})
}

func (m *model) peerFolderKey(k tea.KeyMsg) tea.Cmd {
	r, key := &m.remote, k.String()
	b := r.browser
	if key == "esc" {
		switch {
		case r.review:
			r.draft, r.review = nil, false
		case r.input != nil:
			r.input = nil
		default:
			r.seq++ // Ignore any outstanding read.
			r.browser, r.loading = nil, false
		}
		return nil
	}
	if r.loading || m.width < 72 || m.height < 20 {
		return nil
	}
	p, pos := b.page, b.active()
	if r.review {
		_, end := m.folderReview()
		b.scroll = min(b.scroll, end)
		switch key {
		case "down", "up":
			b.scroll = min(end, max(0, b.scroll+step(key)))
		case "a":
			if b.scroll < end {
				r.notice = "Scroll to the end of the path before applying."
				return nil
			}
			edit := *r.draft
			return m.sendPeerSettings(dm.SettingsRequest{Peer: r.peer.ID, Revision: r.settings.Revision, Edit: &edit})
		}
		return nil
	}
	if r.input != nil {
		if key == "enter" {
			name := r.input.Value()
			if !dm.ValidFolderName(name) || len(p.Path)+len(name)+1 > 4096 {
				r.notice = "Use a visible, unprotected name without slashes or outer spaces."
				return nil
			}
			r.draft = &dm.PeerEdit{Kind: "mkdir", ID: p.CreateToken, Value: path.Join(p.Path, name)}
			r.review, b.scroll = true, 0
			return nil
		}
		var cmd tea.Cmd
		*r.input, cmd = r.input.Update(k)
		return cmd
	}
	first := 0
	if r.useFolderRow() {
		first = 1
	}
	switch key {
	case "up", "down":
		if n := len(p.Entries) + first; n > 0 {
			pos.row = (pos.row + step(key) + n) % n
		}
	case "enter", "right", " ":
		if pos.row < first {
			if key != "right" {
				r.reviewFolder()
			}
		} else if i := pos.row - first; i < len(p.Entries) {
			b.reviewChild = key == " "
			return m.openPeerFolder(dm.FolderQuery{Path: path.Join(p.Path, p.Entries[i])})
		}
	case "left", "backspace":
		if p.Path == "" {
			r.browser = nil
			break
		}
		for len(b.trail) > 1 && b.active().query.Path == p.Path {
			b.trail = b.trail[:len(b.trail)-1]
		}
		return m.readPeerFolder()
	case "pgdown":
		if p.Next != "" {
			return m.openPeerFolder(dm.FolderQuery{Path: p.Path, After: p.Next})
		}
	case "pgup":
		if pos.query.After != "" && len(b.trail) > 1 {
			b.trail = b.trail[:len(b.trail)-1]
			return m.readPeerFolder()
		}
	case "u":
		r.reviewFolder()
	case "n":
		if p.CreateToken == "" {
			r.notice = "Open a writable folder on the receiver first."
			break
		}
		in := textinput.New()
		in.Width, in.CharLimit = m.width-10, 255
		in.Placeholder = "New folder name"
		in.KeyMap.Paste.SetEnabled(false)
		r.input = &in
		return in.Focus()
	}
	return nil
}

// Remote names are validated before display. Preserve spaces and show
// every character during review, including long or double-width suffixes.
func folderTail(name string, width int) string {
	if n := ansi.StringWidth(name); n > width {
		return ansi.TruncateLeft(name, n-width+1, "…")
	}
	return name
}

func (m model) folderReview() ([]string, int) {
	r := m.remote
	lines := []string{dim("  Current inbox")}
	current := r.settings.InboxPath
	if current == "" {
		current = "Path hidden by receiver"
	}
	for _, line := range strings.Split(ansi.Hardwrap(current, m.width-6, true), "\n") {
		lines = append(lines, "    "+line)
	}
	action := "  Use this folder"
	if r.draft.Kind == "mkdir" {
		action = "  Create and use this new folder"
	}
	lines = append(lines, dim(action))
	for _, line := range strings.Split(ansi.Hardwrap(r.draft.Value, m.width-6, true), "\n") {
		lines = append(lines, strong(mint, "    "+line))
	}
	return lines, max(0, len(lines)-(m.height-12))
}

func (m model) peerFolderView(body []string) string {
	r := m.remote
	p, pos := r.browser.page, r.browser.active()
	w, n := m.width, len(body)
	if r.review {
		body[3] = hot("  Review default inbox   ·   " + clean(r.peer.Name, w-31))
		lines, end := m.folderReview()
		at := min(end, r.browser.scroll)
		copy(body[4:n-4], lines[at:])
		body[n-3] = dim("  Future downloads and copies use this inbox. Existing files stay put.")
		if end > 0 {
			if at < end {
				return hints("↑↓", "Review full path", "Esc", "Back")
			}
			return hints("a", "Apply", "↑↓", "Scroll", "Esc", "Back")
		}
		return hints("a", "Apply", "Esc", "Back")
	}
	if r.input != nil {
		body[3] = hot("  New inbox folder")
		body[5] = dim("  Inside   ") + folderTail(p.Path, w-14)
		body[7] = "  " + r.input.View()
		body[9] = dim("  The folder is created only after review. Existing items stay put.")
		return hints("Ctrl+U", "Clear", "Enter", "Review", "Esc", "Cancel")
	}
	title, location := "  YOLO   /   Choose an inbox", "Starting places"
	if p.Path != "" {
		location = folderTail(p.Path, w-5)
	}
	free := ""
	if p.FreeBytes >= 0 {
		free = dim(size(p.FreeBytes) + " free  ")
	}
	body[3] = ends(strong(mint, title), free, w)
	body[4] = strong(sky, "  "+location)
	first := 0
	if r.useFolderRow() {
		first = 1
		mark := "    "
		if pos.row == 0 {
			mark = "  › "
		}
		body[5] = selectLine(mark+"Use this folder   ·   "+folderTail(path.Base(p.Path), w-30), pos.row == 0, w)
	}
	limit := n - 10
	child := pos.row - first
	start := max(0, child-limit+1)
	for i := start; i < min(len(p.Entries), start+limit); i++ {
		mark := "    "
		if i == child {
			mark = "  › "
		}
		body[6+i-start] = selectLine(mark+folderTail(p.Entries[i], w-9)+"/", i == child, w)
	}
	if len(p.Entries) == 0 {
		body[6] = dim("    No visible subfolders")
	}
	if p.Next != "" || pos.query.After != "" {
		body[3] = ends(strong(mint, title), dim("PgUp / PgDn   ·   More folders  "), w)
	}
	switch {
	case p.Path == "" && len(p.Entries) == 0:
		body[6] = dim("    No available locations")
		body[n-3] = dim("  Check the home folder and mounted drives on the receiver.")
	case p.Path == "":
		body[n-3] = dim("  Open a location on the receiver. Only folder names are shown.")
	case p.Path == r.settings.InboxPath:
		body[n-3] = dim("  Current inbox   ·   n New folder")
	case p.SelectToken != "":
		body[n-3] = hints("  u", "Use this folder", "n", "New inbox inside this folder")
	case p.CreateToken != "":
		body[n-3] = hints("  n", "Create a new inbox here or open a subfolder")
	default:
		body[n-3] = dim("  Browse only · choose a writable folder owned by this peer.")
	}
	if child < 0 {
		return hints("↑↓", "Move", "Enter", "Review folder", "←", "Up", "Esc", "Settings")
	}
	return hints("↑↓", "Move", "Enter", "Open", "Space", "Choose", "←", "Up", "Esc", "Settings")
}
