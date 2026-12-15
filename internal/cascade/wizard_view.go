package cascade

import (
	"strings"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/charmbracelet/x/ansi"
)

// Shorten the command on the saved screen without treating characters in
// a configured directory as shell syntax, including spaces and quotes.
func setupArgument(path string) string {
	prefix := ""
	if short := homeFolder(path); strings.HasPrefix(short, "~/") {
		prefix, path = `"$HOME"/`, short[2:]
	}
	return prefix + "'" + strings.ReplaceAll(path, "'", "'\\''") + "'"
}

func (f field) answer(compact bool) string {
	switch f.name {
	case participants:
		switch f.value {
		case OpenLAN:
			return "Everyone on my LAN (automatic)"
		case NamedLAN:
			return "Computers with a shared password"
		case YOLO:
			return "YOLO · password + peer controls"
		case CreateGroup:
			if compact {
				return "Private invitations (advanced)"
			}
			return "Individually invited computers (advanced)"
		}
	case behavior:
		switch f.value {
		case "automatic":
			return "Send and receive automatically"
		case "":
			return "Send only"
		case "manual":
			return "Ask before receiving"
		}
	}
	return f.value
}

func openLANNotice(receive string) string {
	switch receive {
	case "automatic":
		return "You automatically accept files from anyone on these LANs."
	case "manual":
		return "Anyone on these LANs can offer files. You approve each job."
	default:
		return "This terminal skips incoming jobs."
	}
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
		if saved := w.result.Saved; saved != nil {
			add(strong(text, "Use "+saved.Preset+" now and make it your default?"))
			add(saved.Trust + "   ·   " + saved.role())
			add(clean(homeFolder(saved.Folder), w.width-6))
			if saved.Trust == OpenLAN {
				add(hot("Use Open LAN only if you trust every connected network."))
			}
			add("")
			stop, note := saved.handoff(w.embedded)
			if note != "" {
				add(hot(note))
				if stop {
					add(strong(mint, "s       Stop & switch to "+saved.Preset+" as your default"))
				}
			} else {
				add(strong(mint, "Enter   Open "+saved.Preset+" now and on future launches"))
			}
			add("Esc     Keep the previous profile as your default")
			add(dim("Your other profiles and files are preserved."))
			add("")
			if !w.showCommand {
				add(hints("c", "Show optional command"))
				return lines
			}
			add(hints("c", "Hide command"))
		}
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
		if (w.options.Existing || w.embedded) && w.result.Saved == nil {
			add("")
			add("Your previous profile and default are unchanged.")
		}
		return lines
	}
	add(hot("Review setup") + "   /   " + strong(text, p.Preset))
	if p.Trust == OpenLAN {
		add(hot("Open LAN   ·   Use only if you trust every connected network."))
		add("Any reachable GoSync service on these LANs can get your downloads.")
		add(openLANNotice(p.Receive))
	}
	add("")
	for _, f := range w.fields() {
		if !f.selected(p) {
			continue
		}
		name := f.name
		switch name {
		case participants:
			name = "Participants"
		case behavior:
			name = "This device"
		}
		add(dim(pad(name, 16)) + f.answer(false))
	}
	add("")
	switch p.Preset {
	case Solo:
		add("Local downloads only. GoSync discovery and receiving are off.")
	case Cascade:
		switch p.Trust {
		case NamedLAN:
			add("Named LAN accepts anyone with this shared password. Keep it secret.")
		case YOLO:
			if p.Receive == "" {
				add("You can manage YOLO receivers. They cannot browse this computer")
				add("or switch on receiving. Closing the last terminal stops sharing.")
			} else {
				add(hot("Everyone with the YOLO password can browse folder names,"))
				add(hot("create or select an inbox, edit labels and change receiving mode."))
				add("Use a unique password. Share it only with people you trust.")
			}
		case CreateGroup, JoinGroup:
			add("Only devices with an identity issued by this group can join.")
		}
		add("Devices relay verified chunks. Finished copies stay independent.")
		if p.Receive != "" {
			add(hot("Once started, receiving continues after the terminal closes."))
		} else if p.Trust != OpenLAN {
			add("This terminal skips incoming jobs.")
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
	case w.options.Profiles != nil && p.Preset != FolderSync:
		if w.embedded {
			add("Save a separate profile, then choose whether to switch.")
		} else {
			add("Create a separate profile, then choose whether to switch.")
		}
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

func (f field) line(p *SetupPlan, focused bool, width int) string {
	mark := "  "
	if focused {
		mark = "› "
	}
	if f.choice() {
		dot := "○ "
		if f.selected(p) {
			dot = "● "
		}
		row := mark + dot + f.answer(width < 45)
		if !focused && f.selected(p) {
			return strong(mint, row)
		}
		return selectLine(row, focused, width)
	}
	value := f.value
	if value == "" {
		value = "Choose…"
	}
	return selectLine(mark+pad(f.name, 12)+clean(value, width-14), focused, width)
}

// Keep both questions and every answer visible at 72 × 20, even when
// joining an invitation group. Spend only the remaining space on headings.
func (w *wizard) form(rows []field, width, height int) []string {
	descriptions := [...]string{
		"Use this computer only. Download a file and keep it here.",
		"Automatically share new downloads.",
		"Create, edit, rename or delete a file. Changes sync across trusted computers.",
	}
	cascade := w.plan().Preset == Cascade
	var lines []string
	spare := height - len(rows) - 2
	if height >= 14 && (!cascade || spare >= 3) {
		lines = append(lines, "")
	}
	if !cascade || height >= 14 && spare >= 3 {
		lines = append(lines, strong(text, presetNames[w.tab]))
	}
	if !cascade || spare > 0 {
		lines = append(lines, strings.Split(ansi.Wordwrap(descriptions[w.tab], width-1, ""), "\n")...)
	}
	if !cascade {
		lines = append(lines, "")
	}
	spread := !cascade && height-len(lines) >= 2*len(rows)
	for i, f := range rows {
		first := f.choice() && (i == 0 || rows[i-1].name != f.name)
		if (spread && i > 0) || (cascade && height >= 17 && spare >= 6 && (first || f.name == "Save to")) {
			lines = append(lines, "")
		}
		if first {
			lines = append(lines, strong(sky, f.name))
		}
		lines = append(lines, f.line(w.plan(), w.row == i, width))
	}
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
	if w.profiles != nil {
		return w.profilesView(l)
	}
	if w.options.Profiles != nil {
		l[0] = ends(hot("  ▞▞ GOSYNC")+strong(text, "   /   Setup wizard"), hints("p", "Saved profiles  "), width)
	}
	if w.review || w.done {
		l[0] = hot("  ▞▞ GOSYNC") + strong(text, "   /   Setup wizard")
		lines := w.summary()
		limit := height - 6
		offset := min(w.scroll, max(0, len(lines)-limit))
		for i, s := range lines[offset:min(len(lines), offset+limit)] {
			l[i+3] = "  " + s
		}
		apply := "Apply"
		if w.plan().Trust == OpenLAN {
			apply = "Apply Open LAN"
		} else if w.plan().Trust == YOLO {
			apply = "Apply YOLO"
		}
		l[height-1] = hints("  a", apply, "Esc", "Back", "q", "Cancel")

		if w.saving {
			l[height-1] = dim("  Saving this profile…")
		}
		if w.done {
			l[height-1] = hints("  Enter", "Start now", "Esc", "Close")
			if w.embedded {
				l[height-1] = hints("  Enter", "Back to Settings")
			}
			if w.result.Saved != nil {
				l[height-1] = hints("  Enter", "Use now & make default", "Esc", "Keep current")
				if stop, note := w.result.Saved.handoff(w.embedded); stop {
					l[height-1] = hints("  s", "Stop & switch", "Esc", "Keep current")
				} else if note != "" {
					l[height-1] = hints("  Esc", "Keep current")
				} else if !w.embedded {
					l[height-1] += "  " + hints("o", "Open once")
				}
			}
		}
		if len(lines) > limit {
			l[height-1] += "  " + hints("↑↓", "Scroll")
		}
		return canvas(l, width)
	}
	tabs := []string{}
	for i, name := range presetNames {
		name = string(rune('1'+i)) + " " + name
		if w.tab == i {
			tabs = append(tabs, label(accent, bg, " "+name+" "))
		} else {
			tabs = append(tabs, dim(" "+name+" "))
		}
	}
	l[2] = ends(hints("  ←", "Previous")+"  "+strings.Join(tabs, " "), hints("→", "Next  "), width)
	l[3] = rule(width)
	panel := (width - 7) / 2
	if w.plan().Preset == Cascade {
		// Leave at least 29 columns for the transfer diagram at 72 × 20.
		panel = max(36, panel+1)
	}
	body := l[4 : height-4]
	a := make([]string, len(body))
	rows := w.fields()
	used := copy(a, w.form(rows, panel, len(body)))
	b := w.diagram(width-7-panel, len(body))
	if len(body) >= 17 && used <= len(body)-4 {
		i := len(body) - 4
		a[i] = rule(panel - 1)
		switch w.plan().Preset {
		case Solo:
			a[i+1], a[i+2] = strong(mint, "Local only"), dim("GoSync discovery is off.")
		case Cascade:
			a[i+1], a[i+2] = strong(mint, "Start on any computer"), dim("Others can share verified parts.")
		case FolderSync:
			a[i+1], a[i+2] = strong(mint, "Trusted computers"), dim("One private identity per device.")
		}
	}
	for i := range body {
		body[i] = "  " + pad(a[i], panel) + " " + paint(lineColor, "│") + "  " + b[i]
	}
	active := rows[w.row]
	l[height-4] = dim("  " + active.hint)
	motion := "Stop motion"
	if w.static {
		motion = "Static · animate"
	}
	l[height-3] = dim("  "+catalog.Clean(active.name)+"  ·  ") + clean(active.value, width-19)
	edit := "Edit"
	if active.choice() {
		edit = "Select"
		if active.selected(w.plan()) {
			l[height-3] = strong(mint, "  ● Selected   ·   ") + active.answer(false)
		} else {
			l[height-3] = dim("  ○ Choose   ·   ") + active.answer(false)
		}
	}
	if width < 77 {
		motion = "Motion"
	}
	l[height-1] = hints("  ↑↓", "Move", "Space", edit, "Enter", "Review", "Esc", "Cancel", "m", motion)
	if !active.selected(w.plan()) {
		l[height-1] = hints("  ↑↓", "Move", "Space/Enter", "Select", "Esc", "Cancel", "m", motion)
	}
	if w.problem != "" {
		l[height-3] = hot("  " + clean(w.problem, width-4))
	}
	if w.edit != nil {
		l[height-4] = hot("  "+active.name) + "  " + dim("Ctrl+U clears")
		l[height-3] = "  " + w.edit.View()
		l[height-1] = hints("  Enter", "Keep edit", "Esc", "Discard edit", "Ctrl+C", "Cancel setup")
	}
	return canvas(l, width)
}
