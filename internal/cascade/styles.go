package cascade

import (
	"fmt"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/charmbracelet/bubbles/filepicker"
	lip "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

const (
	bg        = "#10192A"
	text      = "#F3F4FF"
	muted     = "#9CAEC9"
	lineColor = "#32445F"
	accent    = "#FFB680"
	sky       = "#81CAFF"
	mint      = "#66DFC1"
	highlight = "#303548"
	track     = "#30415C"
)

func paint(c, s string) string  { return lip.NewStyle().Foreground(lip.Color(c)).Render(s) }
func strong(c, s string) string { return lip.NewStyle().Foreground(lip.Color(c)).Bold(true).Render(s) }
func label(background, fg, s string) string {
	return lip.NewStyle().Background(lip.Color(background)).Foreground(lip.Color(fg)).Bold(true).Render(s)
}
func dim(s string) string { return paint(muted, s) }
func hot(s string) string { return strong(accent, s) }
func rule(n int) string   { return paint(lineColor, strings.Repeat("─", n)) }
func pad(s string, n int) string {
	s = ansi.Truncate(s, n, "…")
	return s + strings.Repeat(" ", max(0, n-lip.Width(s)))
}
func right(s string, n int) string          { return strings.Repeat(" ", max(0, n-lip.Width(s))) + s }
func ends(left, right string, w int) string { return pad(left, max(0, w-lip.Width(right))) + right }
func clean(s string, n int) string          { return ansi.Truncate(catalog.Clean(s), n, "…") }
func bar(pct, n int) string {
	n = max(0, n)
	missing := "━"
	if lip.ColorProfile() == termenv.Ascii {
		missing = "─"
	}
	if pct < 0 {
		return paint(track, strings.Repeat(missing, n))
	}
	filled := n * min(pct, 100) / 100
	return paint(accent, strings.Repeat("━", filled)) + paint(track, strings.Repeat(missing, n-filled))
}

func missingGlyph() string {
	if lip.ColorProfile() == termenv.Ascii {
		return "·"
	}
	return "▮"
}
func size(n int64) string {
	if n < 0 {
		return "—"
	}
	for _, unit := range []struct {
		suffix string
		scale  int64
	}{{"TB", 1e12}, {"GB", 1e9}, {"MB", 1e6}, {"KB", 1e3}} {
		if n >= unit.scale {
			return fmt.Sprintf("%s %s", decimal(float64(n)/float64(unit.scale)), unit.suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}
func decimal(n float64) string { return strings.TrimSuffix(fmt.Sprintf("%.1f", n), ".0") }
func speed(n int64) string     { return size(n) + "/s" }
func elapsed(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", max(0, int(d.Seconds())))
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	default:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
}

// Apply the palette to unstyled text and spaces as well as colored spans.
// Lip Gloss resets attributes between spans, including the background.
func canvas(lines []string, width int) string {
	style := lip.NewStyle().Background(lip.Color(bg)).Foreground(lip.Color(text))
	base := strings.TrimSuffix(style.Render("x"), "x\x1b[0m")
	if !strings.HasPrefix(base, "\x1b[") {
		base = ""
	}
	for i, s := range lines {
		s = pad(s, width)
		if base != "" {
			s = base + strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+base) + "\x1b[0m"
		}
		lines[i] = s
	}
	return strings.Join(lines, "\n")
}

func (m model) View() string {
	if m.wizard != nil {
		return m.wizard.View()
	}
	if m.exit != nil {
		return m.exitView()
	}
	if m.showFolders && m.page == pageMain && m.folders != nil {
		return m.folders.View()
	}
	if m.width < 72 || m.height < 20 {
		return ansi.Truncate("GoSync · enlarge terminal to 72 × 20 · Ctrl+C exits", max(1, m.width), "")
	}
	if m.page != pageMain {
		return m.navigationView()
	}
	return canvas(m.screen(), m.width)
}

func quantity(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

func (m model) header(numbered bool) string {
	items := []string{}
	for i, name := range []string{"Search", "Split", "Transfers"} {
		tab := "  " + name + "  "
		if numbered {
			tab = fmt.Sprintf(" %d %s ", i+1, name)
		}
		if i == m.layout {
			items = append(items, label(accent, bg, tab))
		} else {
			items = append(items, dim(tab))
		}
	}
	count := 0
	for _, p := range m.visiblePeers() {
		if p.Online {
			count++
		}
	}
	online := quantity(count, "peer")
	if m.width >= 88 {
		online += " online"
	}
	if m.snap.LAN != "" {
		mode := "Open LAN"
		if m.snap.LAN == "named" {
			mode = "Named LAN"
		} else if m.snap.LAN == "yolo" {
			mode = YOLO
		}
		online = mode + " · " + quantity(count, "peer")
	}
	logo := "▞▞ GOSYNC  "
	if m.width < 80 {
		logo = "▞▞  "
	}
	tabs := hints("F2", "Menu") + "  " + strings.Join(items, "")
	left := hot(logo) + tabs
	if m.host.LocalOnly {
		online = "Local only"
		if !m.interactive() && m.roleLabel() != "" {
			online = "Service · " + online
		}
	} else if role := m.roleLabel(); role != "" {
		space := m.width - lip.Width(left) - 4
		if lip.Width(role+" · "+online) > space {
			left = hot("▞▞  ") + tabs
			space = m.width - lip.Width(left) - 4
		}
		if lip.Width(role+" · "+online) > space && !m.interactive() {
			role = "Service"
		}
		if lip.Width(role+" · "+online) > space {
			if m.snap.LAN != "" {
				online, _, _ = strings.Cut(online, " · ")
			} else {
				online = quantity(count, "peer")
			}
		}
		online = role + " · " + online
	}
	status := paint(mint, "● ") + strong(text, online)
	rates := paint(sky, fmt.Sprintf("↓ %.1f", float64(m.snap.Down)/1e6)) + "  " + hot(fmt.Sprintf("↑ %.1f", float64(m.snap.Up)/1e6)) + dim(" MB/s")
	if lip.Width(left)+lip.Width(status)+lip.Width(rates)+4 <= m.width {
		status += "   " + rates
	}
	return ends(left, status, m.width)
}

func hints(parts ...string) string {
	var output []string
	for i := 0; i < len(parts); i += 2 {
		output = append(output, hot(parts[i])+" "+dim(parts[i+1]))
	}
	return strings.Join(output, "  ")
}
func folderHints() string {
	return hints("Enter", "Choose", "→", "Open", "←", "Back", "Ctrl+D", "Use current folder", "Esc", "Cancel")
}

func (m model) transferHints(actions []string) string {
	// Preserve actions for the selected copy and the route back to Search.
	// Next and Files are also accessible through Jobs and Help.
	room := m.width - lip.Width(hints("?", "Help")) - 1
	nav := []string{"↑↓", "Peer", "Enter", "Inspect"}
	if m.detail {
		nav = []string{"←→", "Range", "Esc", "Back"}
	} else if m.layout != transferView {
		nav[3] = "Expand"
	}
	row := func(extras ...string) string {
		return hints(append(append(nav, actions...), extras...)...)
	}
	multiple := len(m.snap.Jobs) > 1
	if multiple {
		if full := row("f", "Files", "Tab", "Search", "[]", "Next", "j", "Jobs"); lip.Width(full) <= room {
			return full
		}
	}
	extras := []string{"f", "Files", "Tab", "Search"}
	if multiple {
		extras = append(extras, "j", "Jobs")
	}
	if files := row(extras...); lip.Width(files) <= room {
		return files
	}
	if compact := row(extras[2:]...); lip.Width(compact) <= room || m.detail {
		return compact
	}
	nav = []string{"↑↓", "Peer", "Enter", "View"}
	return row(extras[2:]...)
}

func (m model) searchHints() string {
	transfers := ""
	if len(m.snap.Jobs) > 0 {
		transfers = "  " + hints("Tab", "Transfers")
	}
	if len(m.filtered) == 0 {
		return hints("/", "Search", "Ctrl+O", "File") + transfers
	}
	nav := hints("/", "Search", "←→", "Category", "Enter", "Details")
	actions := "  " + hints("d", "Download") + transfers
	full := nav + "  " + hints("Space", "Mark") + actions
	if lip.Width(full)+lip.Width(hints("?", "Help"))+1 <= m.width {
		return full
	}
	return nav + actions
}

func (m model) footer() string {
	switch {
	case m.confirm != nil:
		if m.confirm.Action == "accept" {
			return hints("a", "Accept", "Esc", "Back")
		}
		return hints("y", "Confirm", "Esc", "Keep")
	case m.history:
		left := hints("↑↓", "Job", "Enter", "Open", "Esc", "Back")
		if i := m.historyRow(); i >= 0 {
			j := m.snap.Jobs[i]
			switch j.State {
			case dm.Offered:
				return left + "  " + hints("a", "Accept", "m", "Folder", "c", "Decline")
			case dm.Complete:
				if j.CanResend {
					return left + "  " + hints("r", "Retry delivery", "x", "Forget")
				}
				return left + "  " + hints("m", "Move", "x", "Forget")
			case dm.Canceled, dm.Removed, dm.Unavailable:
				return left + "  " + hints("x", "Forget")
			case dm.Paused:
				left += "  " + hints("p", resumeLabel(j))
			case dm.Failed, dm.NeedsFolder, dm.NeedsDestination:
				left += "  " + hints("r", "Retry")
			default:
				if dm.Active(j.State) {
					left += "  " + hints("p", "Pause")
				}
			}
			if canMove(j.State, true) {
				left += "  " + hints("m", "Move")
			}
			return left + "  " + hints("c", "Cancel")
		}
		return left
	case m.disabled != nil:
		return hints("↑↓", "Select", "Space", "Toggle", "a", "All", "Enter", "Apply", "Esc", "Cancel")
	case m.options != nil:
		return hints("↑↓", "Choose", "Enter", "Select", "s", "Remember / reset", "Esc", "Back")
	case m.review != nil:
		return hints("↑↓", "Review", "Enter", "Start", "Esc", "Back")
	case m.selectPeers:
		return hints("↑↓", "Select", "Space", "Include", "→", "Destination", "Enter", "Apply", "Esc", "Cancel")
	case m.files:
		return hints("↑↓", "File", "PgUp/PgDn", "Scroll", "Esc", "Back")
	case m.help:
		return hints("Esc", "Back")
	case m.picker != nil:
		if m.picker.DirAllowed {
			return folderHints()
		}
		return hints("Enter", "Choose", "←", "Back", "Esc", "Cancel")
	case m.input.Focused():
		query := strings.TrimSpace(m.input.Value())
		keys := []string{"Enter", "Search", "Ctrl+O", "File"}
		if query == "" {
			keys[1] = "Browse"
		} else if catalog.Direct(query) {
			keys = []string{"Enter", "Add", "Ctrl+D", "Save to"}
		}
		if len(m.snap.Jobs) > 0 {
			keys = append(keys, "Tab", "Transfers")
		}
		return hints(append(keys, "Esc", "Navigate", "Ctrl+C", m.exitLabel())...)
	case m.detail && !m.transfer:
		return hints("d", "Download", "D", "Choose folder", "u", "Devices", "Esc", "Back")
	}
	var left string
	if m.transfer {
		left = hints("Tab", "Search")
		if j := m.job(); j.ID != "" {
			var parts []string
			switch j.State {
			case dm.Complete:
				if j.CanResend {
					parts = append(parts, "r", "Retry delivery")
				}
			case dm.Paused:
				if j.ReviewZIP {
					return hints("p", "Review ZIP", "c", "Cancel", "j", "Jobs", "Tab", "Search", "?", "Help")
				}
				parts = append(parts, "p", "Resume")
			case dm.NeedsDestination:
				return hints("u", "Correct destinations", "r", "Retry", "c", "Cancel", "j", "Jobs", "Tab", "Search", "?", "Help")
			case dm.Failed, dm.NeedsFolder:
				parts = append(parts, "r", "Retry")
			case dm.Offered:
				return hints("a", "Accept", "m", "Choose folder", "c", "Decline", "j", "Jobs", "Tab", "Search", "?", "Help")
			case dm.Running, dm.Queued, dm.Waiting, dm.Verifying:
				parts = append(parts, "p", "Pause")
			}
			if m.deviceID != "" && m.deviceID != m.snap.Device.ID {
				if j.Origin == m.snap.Device.ID && canMove(j.Device(m.deviceID).State, false) {
					parts = append(parts, "m", "Request move")
				}
			} else if canMove(j.State, true) {
				parts = append(parts, "m", "Move")
			}
			left = m.transferHints(parts)
		}
	} else {
		left = m.searchHints()
	}
	controls := hints("b", "Peers", "s", "Sources", "?", "Help", "q", m.exitLabel())
	if lip.Width(left)+lip.Width(controls)+1 > m.width {
		controls = hints("?", "Help", "q", m.exitLabel())
	}
	if lip.Width(left)+lip.Width(controls)+1 > m.width {
		controls = hints("?", "Help")
	}
	return ends(left, controls, m.width)
}

func (m model) screen() []string {
	l := make([]string, m.height)
	l[1] = rule(m.width)
	body := l[2 : m.height-2]
	numbered := false
	switch {
	case m.confirm != nil:
		body[2] = hot("Cancel the local download and remove its partial data?")
		if m.confirm.Action == "accept" {
			body[2] = hot("Accept this download here?")
			body[6] = dim(clean(m.confirm.Folder, m.width))
		}
		if m.confirm.Action == "forget" {
			body[2] = hot("Forget this job and stop sharing it on this device?")
			body[6] = dim("Finished files will stay on disk.")
		}
		if m.confirm.Action == "resume" {
			body[2] = hot("Download this unexpected ZIP?")
			body[9] = dim("The search title did not end in .zip.")
			body[10] = dim("Confirm only if you trust this file. Sharing settings apply.")
		}
		if m.confirm.Action == "move" {
			body[2] = hot("Move the finished copy on this device?")
			body[6] = dim("Destination   ") + clean(m.confirm.Folder, m.width-15)
			body[8] = dim("GoSync keeps the original until the new copy is verified.")
		}
		for _, j := range m.snap.Jobs {
			if j.ID == m.confirm.ID {
				if m.confirm.Action == "cancel" && j.State == dm.Offered {
					body[2] = hot("Decline this incoming offer?")
				}
				body[4] = strong(text, clean(j.Name, m.width))
				if m.confirm.Action == "resume" {
					// Show the full verified filename, including its suffix.
					for i, line := range strings.Split(ansi.Hardwrap(catalog.Clean(j.Name), m.width-2, true), "\n") {
						body[4+i] = strong(text, line)
					}
				}
			}
		}
	case m.history:
		m.historyScreen(body)
	case m.picker != nil:
		pickerView(body, m.picker, m.width)
	case m.disabled != nil:
		m.sourceScreen(body)
	case m.options != nil:
		m.optionsView(body)
	case m.review != nil:
		m.reviewScreen(body)
	case m.selectPeers:
		m.targetScreen(body)
	case m.help:
		m.helpScreen(body)
	case m.files:
		m.filesScreen(body)
	case m.detail && !m.transfer:
		numbered = true
		m.resultDetails(body)
	default:
		numbered = !m.input.Focused()
		w := m.width
		panel := m.sidebar && m.sidebarFits()
		if panel {
			w -= 22
		}
		if m.layout == transferView {
			m.transferScreen(body, w)
		} else {
			m.browse(body, w)
		}
		if panel {
			m.peerPanel(body)
		}
	}
	l[0] = m.header(numbered)
	l[m.height-2] = rule(m.width)
	if time.Now().Before(m.arrivalUntil) {
		l[m.height-2] = strong(mint, clean(m.arrival, m.width))
	}
	if m.notice != "" {
		l[m.height-2] = hot(clean(m.notice, m.width))
	}
	if m.connectionError != "" {
		l[m.height-2] = hot(m.connectionError)
	}
	l[m.height-1] = m.footer()
	return l
}

func pickerView(body []string, picker *filepicker.Model, w int) {
	body[0] = hot(clean(picker.CurrentDirectory, w))
	// Filenames and symlink targets may contain terminal controls.
	// Apply our own selection styling after stripping those sequences.
	for i, line := range strings.Split(ansi.Strip(picker.View()), "\n") {
		if i+2 >= len(body) {
			break
		}
		if strings.HasPrefix(line, picker.Cursor) {
			body[i+2] = label(highlight, accent, pad(clean(line, w), w))
		} else {
			body[i+2] = "  " + clean(line, w-2)
		}
	}
}
