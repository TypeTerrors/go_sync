package cascade

import (
	"strings"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/charmbracelet/x/ansi"
)

func (w *wizard) diagram() []string {
	// Offsets show the verified prefixes available at successive hops.
	progress := func(delay int) string {
		count := max(0, min(12, w.frame-delay))
		if w.static {
			count = 12 - delay
		}
		return paint(mint, strings.Repeat("▰", count)) + paint(track, strings.Repeat("▱", 12-count))
	}
	pulse := func(delay int) string {
		chars := []rune("──────")
		if !w.static {
			chars[(w.frame+6-delay)%6] = '●'
		}
		return paint(accent, string(chars)+"→")
	}
	switch w.plan().Preset {
	case Solo:
		return []string{strong(sky, "  Link or search result"), "", "     " + pulse(0) + "  " + progress(0), "",
			strong(mint, "  This computer"), "  Local downloads", "", dim("  No GoSync sharing")}
	case Cascade:
		return []string{strong(sky, "  Origin for this download"), "  " + progress(0),
			dim("  ├") + pulse(1) + strong(mint, " NAS → Movies"), "  " + dim("│") + "  " + progress(2),
			dim("  │   └") + pulse(3) + strong(mint, " Mini → TV"), "  " + dim("│") + "      " + progress(5),
			dim("  └") + pulse(1) + strong(sky, " Desk → Inbox"), "     " + progress(3),
			"", dim("  Verified chunks can relay.")}
	default:
		action := []string{"Create", "Edit", "Rename", "Delete"}[w.frame/6]
		if w.static {
			action = "Edits"
		}
		return []string{strong(sky, "  Laptop") + "    " + hot(action),
			"     ⇅       " + progress(0),
			strong(mint, "  Desktop") + "   ⇄   " + strong(sky, "Server"),
			"     " + progress(2),
			"", dim("  Any device can edit."), dim("  Deletions sync too."), "", hot("  Keep a separate backup.")}
	}
}

// Shorten the command on the saved screen without treating characters in
// a configured directory as shell syntax, including spaces and quotes.
func setupArgument(path string) string {
	prefix := ""
	if short := homeFolder(path); strings.HasPrefix(short, "~/") {
		prefix, path = `"$HOME"/`, short[2:]
	}
	return prefix + "'" + strings.ReplaceAll(path, "'", "'\\''") + "'"
}

func (w *wizard) summary() []string {
	p := w.plan()
	var lines []string
	add := func(s string) {
		lines = append(lines, strings.Split(ansi.Wrap(s, max(1, w.width-6), ""), "\n")...)
	}
	if w.done {
		add(strong(mint, "✓ Saved   ·   "+p.Preset))
		add("")
		flags := w.result.Args()
		command := "gosync --mode=terminal "
		if w.result.Config != "" {
			command = "gosync "
		} else if p.Receive != "" {
			command = "gosync --service "
		}
		add("Command for this profile")
		invoke, arg := command+flags[0], setupArgument(w.result.Path())
		if ansi.StringWidth(invoke+" "+arg) > w.width-6 {
			add(strong(sky, invoke+" \\"))
			add(strong(sky, "  "+arg))
		} else {
			add(strong(sky, invoke+" "+arg))
		}
		if p.Preset == FolderSync && p.Trust == CreateGroup {
			add("")
			add("Issue each additional device its own identity with gosync trust issue.")
			add("Private authority")
			add(strong(sky, "AUTHORITY="+setupArgument(w.result.Authority)))
			add("Keep the signing key private. Join using folder ID " + p.FolderID + ".")
		}
		if w.options.Existing || w.embedded {
			add("")
			add("Your previous profile and default are unchanged.")
		}
		return lines
	}
	add(hot("Review setup") + "   /   " + strong(text, p.Preset))
	add("")
	for _, f := range w.fields() {
		add(dim(pad(f.name, 16)) + f.value)
	}
	add("")
	switch p.Preset {
	case Solo:
		add("Local downloads only. GoSync discovery and receiving are off.")
	case Cascade:
		if p.Trust == NamedLAN {
			add("Any device with this private phrase can join. Keep it secret.")
		} else {
			add("Only devices with an identity issued by this group can join.")
		}
		add("One origin per download. Completed copies remain independent.")
		if p.Receive != "" {
			add(hot("Once started, receiving continues after the terminal closes."))
		}
	case FolderSync:
		if p.Trust == CreateGroup {
			add("Publish this folder to a new group with private device identities.")
		} else {
			add("Join a trusted group with an empty folder and a private identity.")
		}
		add(hot("All trusted peers can create, edit, rename and delete shared files."))
	}
	add("")
	switch {
	case w.embedded:
		add("Save a separate profile. This terminal and its peer stay as they are.")
	case w.options.Existing:
		add("Create a separate profile. Keep the existing default.")
	default:
		add("This becomes your default profile.")
	}
	add(dim("No login or system service will be installed."))
	return lines
}

func (w *wizard) View() string {
	width, height := w.width, w.height
	if width < 72 || height < 20 {
		return ansi.Truncate("GoSync setup · use 72 × 20 or larger · Esc Back", max(1, width), "")
	}
	l := make([]string, height)
	l[0] = ends(hot("  ▞▞ GOSYNC")+strong(text, "   /   Setup wizard"), dim("Preview   ·   no changes yet  "), width)
	l[1], l[height-2] = rule(width), rule(width)
	if w.review || w.done {
		l[0] = hot("  ▞▞ GOSYNC") + strong(text, "   /   Setup wizard")
		lines := w.summary()
		limit := height - 6
		offset := min(w.scroll, max(0, len(lines)-limit))
		for i, s := range lines[offset:min(len(lines), offset+limit)] {
			l[i+3] = "  " + s
		}
		l[height-1] = hints("  a", "Apply", "Esc", "Back", "q", "Cancel")

		if w.saving {
			l[height-1] = dim("  Saving this profile…")
		}
		if w.done {
			l[height-1] = hints("  Enter", "Start now", "Esc", "Close")
			if w.embedded {
				l[height-1] = hints("  Enter", "Back to Settings")
			}
		}
		if len(lines) > limit {
			l[height-1] += "  " + hints("↑↓", "Scroll")
		}
		return canvas(l, width)
	}
	tabs := []string{}
	for i, name := range presetNames {
		if w.tab == i {
			tabs = append(tabs, label(accent, bg, " "+name+" "))
		} else {
			tabs = append(tabs, dim(" "+name+" "))
		}
	}
	l[2] = ends(hints("  ←", "Previous")+"  "+strings.Join(tabs, " "), hints("→", "Next  "), width)
	l[3] = rule(width)
	panel := (width - 7) / 2
	body := l[4 : height-4]
	a, b := make([]string, len(body)), make([]string, len(body))
	descriptions := [...]string{
		"Use this computer only. Download a file and keep it here.",
		"Any device can start a download. One or many receivers keep independent copies.",
		"Create, edit, rename or delete a file. Trusted peers keep the folder in sync.",
	}
	gap := 0
	if len(body) >= 14 {
		gap = 1
	}
	a[gap] = strong(text, presetNames[w.tab])
	b[gap] = dim("  HOW FILES MOVE   ·   Example")
	desc := strings.Split(ansi.Wordwrap(descriptions[w.tab], panel-1, ""), "\n")
	copy(a[gap+1:], desc)
	rows := w.fields()
	y := gap + len(desc) + 2
	stride := 1
	if len(body)-y >= 2*len(rows) {
		stride = 2
	}
	for i, f := range rows {
		current := w.row == i
		mark := "  "
		if current {
			mark = "› "
		}
		value := f.value
		if value == "" {
			value = "Choose…"
		}
		pos := y + i*stride
		if pos < len(a) {
			a[pos] = selectLine(mark+pad(f.name, 12)+clean(value, panel-15), current, panel)
		}
	}
	copy(b[gap+1:], w.diagram())
	if len(body) >= 17 && len(body)-4 > y+(len(rows)-1)*stride {
		i := len(body) - 4
		a[i], b[i] = rule(panel-1), "  "+rule(panel-3)
		switch w.tab {
		case 0:
			a[i+1], a[i+2] = strong(mint, "Local only"), dim("GoSync discovery is off.")
			b[i+1], b[i+2] = strong(sky, "  One copy"), dim("  Removing it deletes your copy.")
		case 1:
			a[i+1], a[i+2] = strong(mint, "Private group"), dim("Grant each folder on its receiver.")
			b[i+1], b[i+2] = strong(sky, "  After verification"), dim("  Deleting here keeps their copies.")
		case 2:
			a[i+1], a[i+2] = strong(mint, "Trusted peers"), dim("One private identity per device.")
			b[i+1], b[i+2] = strong(sky, "  Example"), dim("  Continue a project on any peer.")
		}
	}
	for i := range body {
		body[i] = "  " + pad(a[i], panel) + " " + paint(lineColor, "│") + " " + b[i]
	}
	l[height-4] = dim("  " + rows[w.row].hint)
	motion := "Pause motion"
	if w.static {
		motion = "Static · animate"
	}
	l[height-3] = dim("  "+catalog.Clean(rows[w.row].name)+"  ·  ") + clean(rows[w.row].value, width-19)
	l[height-1] = hints("  ↑↓", "Field", "Space", "Edit", "Enter", "Review", "Esc", "Cancel", "m", motion)
	if width < 77 {
		l[height-1] = hints("  ↑↓", "Field", "Space", "Edit", "Enter", "Review", "Esc", "Cancel", "m", "Motion")
	}
	if w.problem != "" {
		l[height-3] = hot("  " + clean(w.problem, width-4))
	}
	if w.edit != nil {
		l[height-4] = hot("  "+rows[w.row].name) + "  " + dim("Ctrl+U clears")
		l[height-3] = "  " + w.edit.View()
		l[height-1] = hints("  Enter", "Keep edit", "Esc", "Discard edit", "Ctrl+C", "Cancel setup")
	}
	return canvas(l, width)
}
