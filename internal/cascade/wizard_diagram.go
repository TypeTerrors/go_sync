package cascade

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	changeFrames  = 6
	diagramFrames = 4 * changeFrames
	laptopDelay   = 2
	desktopDelay  = 4
)

// Diagrams are local examples. They never read the user's files or peers.
func centered(s string, width int) string {
	n := max(0, width-ansi.StringWidth(s))
	return strings.Repeat(" ", n/2) + s + strings.Repeat(" ", n-n/2)
}

func diagramBox(width int, color, title string, details ...string) []string {
	edge := strings.Repeat("─", width-2)
	side := dim("│")
	rows := []string{dim("╭" + edge + "╮"), side + centered(strong(color, title), width-2) + side}
	for _, detail := range details {
		rows = append(rows, side+centered(detail, width-2)+side)
	}
	return append(rows, dim("╰"+edge+"╯"))
}

// The two copies start before the download finishes, but can never lead it.
func (w *wizard) downloadPercent(delay int) int {
	frame := w.frame
	if w.static {
		frame = diagramFrames / 2
	}
	return min(100, max(0, frame+1-delay)*6)
}

func (w *wizard) downloadBox(width int, color, title string, delay int, compact bool) []string {
	pct := w.downloadPercent(delay)
	percent := strong(color, fmt.Sprintf("%3d%%", pct))
	if compact && delay == 0 {
		return diagramBox(width, color, title, "Guide.pdf  "+percent)
	}
	n := width - 9
	done := n * pct / 100
	bar := paint(mint, strings.Repeat("▰", done)) + paint(track, strings.Repeat("▱", n-done)) + " " + percent
	if compact {
		return diagramBox(width, color, title, bar)
	}
	return diagramBox(width, color, title, "Guide.pdf", bar)
}

// Alternate the computer making each change. Show the other folder catching
// up halfway through each six-frame step, including after a deletion.
func (w *wizard) folderExample() (local, remote, action string) {
	files := [...]string{"No files", "Notes.txt  ·  1 line", "Notes.txt  ·  2 lines", "Plan.txt  ·  2 lines", "No files"}
	if w.static {
		return files[2], files[2], "Both ways"
	}
	step := w.frame / changeFrames
	action = [...]string{"Created", "Edited", "Renamed", "Deleted"}[step]
	local, remote = files[step+1], files[step]
	if w.frame%changeFrames >= changeFrames/2 {
		remote = local
	} else if step%2 == 1 {
		local, remote = remote, local
	}
	return
}

// The same arrows remain legible with motion disabled. For a sync example
// emphasize the active direction and move the dot until both folders agree.
func (w *wizard) arrow(row, height int, upward bool) string {
	head := "▼"
	if upward {
		head, row = "▲", height-1-row
	}
	active, pulse := true, w.frame%height
	switch w.plan().Preset {
	case Solo:
		active = w.downloadPercent(0) < 100
	case Cascade:
		active = w.downloadPercent(desktopDelay) < 100
	case FolderSync:
		active = upward == (w.frame/changeFrames%2 == 1)
		pulse = (w.frame % changeFrames) * (height - 1) / (changeFrames / 2)
	}
	glyph := "│"
	if row == height-1 {
		glyph = head
	} else if !w.static && active && pulse == row {
		glyph = "●"
	}
	if active || w.static {
		return hot(glyph)
	}
	return dim(glyph)
}

// A pulse splits in two so the fan-out is visible even on a short terminal.
func (w *wizard) fork(arm int) string {
	if w.static || w.downloadPercent(desktopDelay) == 100 {
		rail := strings.Repeat("─", arm)
		return hot("╭" + rail + "┴" + rail + "╮")
	}
	at := (w.frame % 5) * (arm - 1) / 4
	near, far := strings.Repeat("─", at), strings.Repeat("─", arm-at-1)
	return hot("╭" + far + "●" + near + "┴" + near + "●" + far + "╮")
}

func (w *wizard) diagramLinks(width, height int, action string) []string {
	rows := make([]string, height)
	for i := range rows {
		down := w.arrow(i, height, false)
		switch w.plan().Preset {
		case Solo:
			rows[i] = down
		case Cascade:
			// Branch directly above the center of each receiving computer.
			arm := width / 4
			switch i {
			case height - 2:
				rows[i] = w.fork(arm)
			case height - 1:
				rows[i] = down + strings.Repeat(" ", 2*arm+1) + down
			default:
				rows[i] = down
			}
		case FolderSync:
			label := ""
			if i == height/2 {
				label = strong(text, action)
			}
			rows[i] = w.arrow(i, height, true) + centered(label, width/2) + down
		}
	}
	return rows
}

// At 72 × 20 the right pane has 29 columns and 12 rows. Give the example
// longer progress bars, connectors and space around the labels as it grows.
func (w *wizard) diagram(width, height int) []string {
	span := min(67, width)
	if span%2 == 0 {
		span--
	}
	box := span - 2*(span/10)
	compact := height < 15
	var top, bottom []string
	var action, caption, note string
	switch w.plan().Preset {
	case Solo:
		top = diagramBox(box, sky, "Download link", "Guide.pdf")
		bottom = w.downloadBox(box, mint, "This computer", 0, compact)
		caption, note = strong(mint, "One local copy"), "No other computer receives it."
	case Cascade:
		top = w.downloadBox(box, sky, "This computer", 0, compact)
		half := (span - 3) / 2
		left := w.downloadBox(half, mint, "Laptop", laptopDelay, compact)
		right := w.downloadBox(half, mint, "Desktop PC", desktopDelay, compact)
		for i := range left {
			bottom = append(bottom, left[i]+"   "+right[i])
		}
		caption, note = strong(mint, "Each computer keeps a copy."), "Deleting one leaves the rest."
	case FolderSync:
		local, remote, change := w.folderExample()
		action = change
		folder := func(color, computer, file string) []string {
			if compact {
				return diagramBox(box, color, computer, file)
			}
			return diagramBox(box, color, computer, dim("Shared folder"), file)
		}
		top = folder(sky, "This computer", local)
		bottom = folder(mint, "Another computer", remote)
		caption, note = hot("Deletions sync too."), "Keep a separate backup."
	}
	footer := []string{caption}
	if height > 12 {
		footer = append(footer, dim(note))
	}
	free := height - 1 - len(top) - len(bottom) - len(footer)
	links := w.diagramLinks(span, min(5, max(2, free/2)), action)
	// Split remaining lines above and below the heading and caption.
	gap := free - len(links)
	rows := make([]string, height)
	rows[gap/4] = centered(strong(text, "HOW FILES MOVE")+dim("   ·   Example"), width)
	y := 1 + gap/4 + (gap+2)/4
	for _, part := range [][]string{top, links, bottom} {
		for _, row := range part {
			rows[y] = centered(row, width)
			y++
		}
	}
	y += (gap + 3) / 4
	for _, row := range footer {
		rows[y] = centered(row, width)
		y++
	}
	return rows
}
