package cascade

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	lip "github.com/charmbracelet/lipgloss"
)

func (m model) tabs() string {
	tabs := []string{}
	for i, cat := range catalog.Categories {
		if i == m.category {
			tabs = append(tabs, label(accent, bg, " "+cat+" "))
		} else {
			tabs = append(tabs, dim(cat))
		}
	}
	return strings.Join(tabs, "   ")
}

func (m model) queryView() string {
	if m.input.Focused() {
		return m.input.View()
	}
	if m.query == "" {
		return dim("Search or paste a link")
	}
	return strong(text, clean(m.query, m.input.Width))
}

func (m model) searchBox(w int) []string {
	c := accent
	if m.transfer {
		c = lineColor
	}
	hint := "/ edit  "
	if m.input.Focused() {
		hint = "Enter ↵  "
	}
	stroke := paint(c, "│")
	content := ends(" "+hot("❯")+" "+m.queryView(), dim(hint), w-2)
	top := "╭"
	if m.settings.SFWOnly {
		top += "─ SFW only "
	}
	return []string{paint(c, top+strings.Repeat("─", w-lip.Width(top)-1)+"╮"), stroke + content + stroke, paint(c, "╰"+strings.Repeat("─", w-2)+"╯")}
}

func (m model) list(output []string, w int) {
	limit := len(output) - 1
	if limit < 1 {
		return
	}
	format := func(mark, title, bytes, seeds string) string {
		return mark + pad(title, w-27) + right(bytes, 11) + right(seeds, 12) + "  "
	}
	title, bytes, seeds := "TITLE", "SIZE", "SEEDS"
	switch m.order {
	case catalog.ByTitle:
		title += " ↑"
	case catalog.BySize:
		bytes += " ↓"
	default:
		seeds += " ↓"
	}
	output[0] = dim(format("  ", title, bytes, seeds))
	if len(m.filtered) == 0 {
		message := "No matching results."
		draft := strings.TrimSpace(m.input.Value())
		switch {
		case m.input.Focused() && catalog.Direct(draft):
			message = "Press Enter to start the download."
		case m.settings.EnabledCount() == 0:
			message = "Press s to enable search sources."
			if m.input.Focused() {
				message = "Press Esc, then s to enable search sources."
			}
		case !m.submitted && !m.input.Focused():
			message = "Press / to type a search or paste a link."
		case !m.submitted && draft == "":
			message = "Type to search, or press Enter to browse."
		case !m.submitted:
			message = "Press Enter to search."
		case m.searching:
			message = "Searching…"
		case len(m.failures) > 0:
			message = "Unavailable · " + strings.Join(m.failures, ", ")
		}
		output[1] = dim("  " + clean(message, w-2))
		return
	}
	start := max(0, m.row-limit+1)
	for i, r := range m.filtered[start:] {
		if i >= limit {
			break
		}
		marker := "  "
		if m.marked[r.ID()] {
			marker = "✓ "
		}
		count := "—"
		if r.Seeds >= 0 {
			count = fmt.Sprint(r.Seeds)
		}
		name := clean(r.Title, w-28)
		if !m.input.Focused() && !m.transfer && i+start == m.row {
			if marker == "  " {
				marker = "› "
			}
			output[i+1] = label(highlight, accent, format(marker, name, size(r.Size), count))
		} else {
			output[i+1] = format(marker, name, size(r.Size), paint(mint, count))
		}
	}
}

func (m model) browse(l []string, w int) {
	copy(l, m.searchBox(w))
	count := fmt.Sprintf("%d results", len(m.filtered))
	if len(m.filtered) > 0 {
		count = fmt.Sprintf("%d of %d", m.row+1, len(m.filtered))
	}
	if m.searching {
		count = "Searching…"
	} else if len(m.failures) > 0 {
		count = fmt.Sprintf("%d unavailable · %s", len(m.failures), count)
	}
	if m.atStart() {
		l[3] = ends(m.tabs(), hints("F1", "Quick tour")+"  ", w)
		m.startView(l[5:], w)
		return
	}
	if !m.submitted && m.input.Focused() && m.input.Value() == "" && len(m.snap.Jobs) > 0 {
		l[3] = ends(m.tabs(), hints("Ctrl+P", "Peers", "F1", "Quick tour")+"  ", w)
	} else {
		l[3] = ends(m.tabs(), dim(count), w)
	}
	j := m.job()
	if j.ID == "" {
		m.list(l[5:], w)
		return
	}
	split := len(l) - 4
	showTree := m.layout == splitView && len(l) >= 18
	if showTree {
		split = len(l) - 10
	}
	m.list(l[5:split-1], w)
	l[split] = rule(w)
	l[split+1] = m.jobLine(j, w)
	if showTree {
		l[split+2] = m.deliveryLine(j, w)
		l[split+3] = routeHeader(w)
		m.routes(l[split+4:split+8], w, false)
		l[split+9] = legend()
	} else {
		here := j.Device(m.snap.Device.ID)
		percent := progress(here, j.Total)
		var peers []string
		for _, p := range m.tree {
			if p.ID != m.snap.Device.ID && len(peers) < 3 {
				peers = append(peers, clean(p.Name, 9)+" "+percentage(progress(p.Progress, j.Total)))
			}
		}
		summary := clean(strings.Join(peers, "  "), min(w/2, 42))
		l[split+3] = m.deliveryLine(j, w)
		l[split+2] = ends(bar(percent, w-lip.Width(summary)-9)+hot("  "+percentage(percent)), dim(summary), w)
	}
}

func (m model) resultDetails(l []string) {
	r := m.selection()
	l[1] = hot("Result details")
	l[3] = strong(text, clean(r.Title, m.width))
	l[5] = dim("Source     ") + clean(r.Provider, m.width-12)
	l[6] = dim("Size       ") + size(r.Size)
	seeds := "Unknown"
	if r.Seeds >= 0 {
		seeds = fmt.Sprint(r.Seeds)
	}
	l[7] = dim("Seeders    ") + seeds
	l[8] = dim("Input      ") + paint(sky, catalog.Kind(r.Link))
	l[10] = rule(m.width)
	devices := "All eligible devices"
	if len(m.targets) > 0 {
		devices = fmt.Sprintf("%d selected", len(m.targets))
	}
	l[12] = dim("Automatic mirroring    ") + strong(text, devices)
	l[14] = dim("Save to    ") + clean(m.snap.Folder, m.width-12)
}

func (m model) sourceScreen(l []string) {
	const width = 60
	margin := strings.Repeat(" ", (m.width-width)/2)
	providers := m.settings.Providers
	active := 0
	for _, p := range providers {
		if !m.disabled[p.Name] {
			active++
		}
	}
	l[1] = margin + ends(hot("Search sources"), paint(mint, fmt.Sprintf("%d of %d enabled", active, len(providers))), width)
	l[2] = margin + rule(width)
	stride := 2
	if len(l) < 20 {
		stride = 1
	}
	capacity := (len(l) - 6) / stride
	start := max(0, m.sourceRow-capacity+1)
	for i, p := range providers[start:] {
		if i >= capacity {
			break
		}
		checkbox := "[✓]"
		if m.disabled[p.Name] {
			checkbox = "[ ]"
		}
		cats := "All categories"
		if len(p.Categories) > 0 {
			cats = clean(strings.Join(p.Categories, "  ·  "), 26)
		}
		if msg := m.sourceErrors[p.Name]; msg != "" && !m.disabled[p.Name] {
			cats = clean(msg, 26)
		}
		name := clean(p.Name, 24)
		row := ends("  "+paint(mint, checkbox)+"  "+strong(text, name), dim(cats+"  "), width)
		if i+start == m.sourceRow {
			row = label(highlight, accent, ends("› "+checkbox+"  "+name, cats+"  ", width))
		}
		l[4+stride*i] = margin + row
	}
	l[len(l)-2] = margin + rule(width)
	state, note := dim("Off"), "Adult results may appear."
	if m.draftSFW {
		state, note = paint(mint, "On"), "Hides likely adult matches. Can miss some."
	}
	l[len(l)-1] = margin + hot("f") + " SFW only  " + state + "  " + dim(note)
}

// A peer reported through a relay may have no direct connection to us.
// Display it in the overview, without implying direct reachability or latency.
func (m model) visiblePeers() []dm.Peer {
	peers := slices.Clone(m.snap.Peers)
	for _, p := range m.job().Progress {
		if p.ID == m.snap.Device.ID {
			continue
		}
		i := slices.IndexFunc(peers, func(other dm.Peer) bool { return other.ID == p.ID })
		if i < 0 {
			peers = append(peers, p.Peer)
		} else if !peers[i].Online && p.Online {
			peers[i] = p.Peer
		}
	}
	return peers
}

func (m model) sidebarFits() bool {
	return m.width >= 92 && m.height >= 24
}

func (m model) peerPanel(l []string) {
	side := make([]string, len(l))
	side[0] = hot("THIS DEVICE")
	side[2] = strong(text, clean(m.snap.Device.Name, 17))
	side[3] = dim("  Local device")
	if m.interactive() {
		side[3] = paint(sky, "  Send only")
	}
	side[5] = rule(17)
	side[6] = hot("PEERS")
	limit := (len(l) - 10) / 3
	start := 0
	peers := m.visiblePeers()
	if m.transfer {
		for i, p := range peers {
			if p.ID == m.deviceID {
				start = max(0, i-limit+1)
			}
		}
	}
	if len(peers) == 0 {
		side[8] = dim("  No peers yet")
	}
	for i, p := range peers[start:] {
		if i >= limit {
			break
		}
		j := 8 + i*3
		status := paint(mint, "● ")
		info := "LAN"
		if p.Mode == "" {
			info = "Relayed"
		} else if p.Latency > 0 {
			info += fmt.Sprintf("  ·  %d ms", max(1, p.Latency.Milliseconds()))
		}
		if !p.Online {
			status = dim("○ ")
			info = "Offline"
			if !p.LastSeen.IsZero() {
				info += " · " + elapsed(time.Since(p.LastSeen))
			}
		}
		name := clean(p.Name, 15)
		side[j] = status + strong(text, name)
		if m.transfer && m.deviceID == p.ID {
			side[j] = label(highlight, mint, pad("› "+name, 17))
		}
		side[j+1] = dim("  " + info)
	}
	side[len(l)-3] = rule(17)
	side[len(l)-2] = hot("RECEIVING")
	mode := map[string]string{"manual": "Manual", "automatic": "Automatic", "off": "Off"}[m.snap.Device.Mode]
	side[len(l)-1] = paint(sky, "● ") + strong(text, mode)
	if m.interactive() {
		side[len(l)-2] = hot("THIS SESSION")
		side[len(l)-1] = dim("No incoming files")
	}
	for i, line := range l {
		l[i] = pad(side[i], 19) + paint(lineColor, "│  ") + line
	}
}

func (m model) helpScreen(l []string) {
	l[0] = hot("GoSync downloads")
	actions := hints("p", "Pause / resume", "r", "Retry", "c", "Cancel", "a", "Accept")
	if m.interactive() {
		actions = hints("p", "Pause / resume", "r", "Retry download or delivery", "c", "Cancel")
	}
	peerView := "Peer sidebar"
	if !m.sidebarFits() {
		peerView = "Peer list"
	}
	copy(l[2:], []string{
		hints("1", "Search", "2", "Split", "3", "Transfers", "Tab", "Switch focus"),
		hints("/", "Search or paste link", "Ctrl+O", "Open local file"),
		hints("←→", "Category", "↑↓", "Move", "o", "Sort", "Space", "Mark"),
		hints("d", "Download", "D", "Choose folder", "Enter", "Details"),
		hints("s", "Sources", "u", "Choose receivers", "b", peerView),
		"",
		hot("Transfers"),
		hints("j", "Jobs", "[ ]", "Previous / next", "↑↓", "Peer", "Enter", "Inspect"),
		hints("←→", "Move chunk range", "f", "Files and metadata"),
		actions,
		hints("m", "Move or choose a folder", "x", "Forget a job and keep its files"),
		hints("Esc", "Back", "q", m.exitLabel(), "Ctrl+C", m.exitLabel()+" from any screen"),
	})
	if len(m.failures) > 0 {
		l[len(l)-1] = dim("Unavailable · " + clean(strings.Join(m.failures, ", "), m.width-16))
	}
}
