package cascade

import (
	"fmt"
	"slices"
	"strings"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

type node struct {
	dm.Progress
	prefix string
}

// Draw the reported suppliers. During failover a child report may arrive
// before its parent, or a stale pair of reports may temporarily form a loop.
func treeFor(j dm.Job) []node {
	if j.Summary {
		return nil
	}
	children := map[string][]dm.Progress{}
	byID := map[string]dm.Progress{}
	for _, p := range j.Progress {
		byID[p.ID] = p
		if p.Parent != "" {
			children[p.Parent] = append(children[p.Parent], p)
		}
	}
	var nodes []node
	visited := map[string]bool{}
	var draw func(dm.Progress, string, string)
	draw = func(p dm.Progress, edge, indent string) {
		if p.ID == "" || visited[p.ID] {
			return
		}
		visited[p.ID] = true
		nodes = append(nodes, node{p, edge})
		for i, c := range children[p.ID] {
			if i == len(children[p.ID])-1 {
				draw(c, indent+"└─ ", indent+"   ")
			} else {
				draw(c, indent+"├─ ", indent+"│  ")
			}
		}
	}
	draw(byID[j.Origin], "", "")
	for _, p := range j.Progress {
		if byID[p.Parent].ID == "" {
			draw(p, "", "")
		}
	}
	for _, p := range j.Progress {
		draw(p, "", "")
	}
	return nodes
}
func (m model) peerRow() int {
	return max(0, slices.IndexFunc(m.tree, func(n node) bool { return n.ID == m.deviceID }))
}
func progress(p dm.Progress, total int64) int {
	if p.State == dm.Removed || p.State == dm.Unavailable {
		return -1
	}
	if p.State == dm.Complete {
		return 100
	}
	if total <= 0 {
		return -1
	}
	return min(100, int(100*float64(p.Bytes)/float64(total)))
}
func percentage(n int) string {
	if n < 0 {
		return "—"
	}
	return fmt.Sprintf("%d%%", n)
}

func chunks(j dm.Job) int {
	if j.Total < 0 {
		maxBytes := int64(0)
		for _, p := range j.Progress {
			maxBytes = max(maxBytes, p.Bytes)
		}
		return int(maxBytes/dm.ChunkSize) + 1
	}
	if j.Total == 0 {
		return 0
	}
	return int((j.Total-1)/dm.ChunkSize) + 1
}

// Every device row covers the same range. A solid cell requires every chunk
// in its interval. For a short file one cell per chunk is enough.
func chunkMap(p dm.Progress, offset, count, width int, color string) string {
	cells := min(count, width)
	if p.State == dm.Complete {
		return pad(paint(color, strings.Repeat("▮", cells)), width)
	}
	var out strings.Builder
	for i := 0; i < cells; i++ {
		start, end := offset+i*count/cells, offset+(i+1)*count/cells
		verified := p.Verified.Count(start, end)
		switch {
		case verified == end-start:
			out.WriteString(paint(color, "▮"))
		case verified > 0 || p.Receiving.Count(start, end) > 0:
			out.WriteString(paint(text, "┆"))
		default:
			out.WriteString(paint(track, missingGlyph()))
		}
	}
	return pad(out.String(), width)
}

func legend() string {
	return "  " + paint(sky, "▮") + dim(" Verified     ") + paint(text, "┆") + dim(" Receiving     ") + paint(track, missingGlyph()) + dim(" Missing")
}
func routeHeader(w int) string {
	return dim(pad("  DEVICE", 19) + pad("CHUNKS", w-43) + right("DONE", 8) + right("RATE", 14))
}

func (m model) jobLine(j dm.Job, w int) string {
	local := j.Device(m.snap.Device.ID)
	title := clean(j.State, 22)
	if title != "" {
		title = strings.ToUpper(title[:1]) + title[1:]
	}
	switch j.State {
	case dm.Running:
		title = "↓ Downloading"
	case dm.Offered:
		title = "Needs approval"
	case dm.Failed:
		title = "r Retry"
	case dm.NeedsDestination:
		title = "Check destination"
	case dm.Moving:
		title = "Moving verified copy"
	case dm.NeedsFolder:
		title = "Needs folder"
	case dm.Waiting:
		title = "Waiting"
		if j.Kind == "Magnet" && j.Total < 0 && j.Origin == m.snap.Device.ID {
			title = "Finding metadata"
		}
	case dm.Complete:
		title = "On this device"
		if len(j.Progress) > 1 {
			title = "All copies ready"
		}
		for _, p := range j.Progress {
			if p.State != dm.Complete {
				title = "Local complete"
				if p.Online && dm.Active(p.State) {
					title = "Mirroring"
				}
				break
			}
		}
	}
	if j.State == dm.Complete && j.Delivery.Shared && (len(j.Delivery.Holders) == 0 || j.Delivery.Offline > 0 || j.Delivery.Pending > 0) && title == "All copies ready" {
		title = "Local complete"
	}
	if len(m.snap.Jobs) > 1 {
		i := slices.IndexFunc(m.snap.Jobs, func(item dm.Job) bool { return item.ID == j.ID })
		title = fmt.Sprintf("%d/%d %s", i+1, len(m.snap.Jobs), title)
	}
	summary := size(local.Bytes)
	if j.Kind == "Magnet" && j.Total < 0 && j.Origin == m.snap.Device.ID {
		summary = swarmCount(j.SwarmPeers)
	}
	if j.Total >= 0 {
		summary += " / " + size(j.Total)
		received := max(local.Bytes, j.SwarmBytes)
		if local.Rate > 0 && j.Total > received {
			remaining := time.Duration(float64(j.Total-received) / float64(local.Rate) * float64(time.Second))
			summary += "   " + elapsed(remaining.Round(time.Second)) + " left"
		}
	}
	if j.Error != "" {
		summary = clean(j.Error, w/2)
	}
	return ends(strong(sky, title)+"  "+strong(text, clean(j.Name, w)), dim("  "+summary), w)
}

func (m model) routes(lines []string, w int, spaced bool) {
	j := m.job()
	stride := 1
	if spaced {
		stride = 2
	}
	capacity := (len(lines) + stride - 1) / stride
	start := max(0, m.peerRow()-capacity+1)
	total := chunks(j)
	for i, n := range m.tree[start:] {
		if i >= capacity {
			break
		}
		color := sky
		if n.ID == j.Origin {
			color = accent
		}
		mark := "  "
		if m.transfer && n.ID == m.deviceID {
			mark = hot("› ")
			color = mint
		}
		rate := speed(n.Rate)
		switch {
		case !n.Online:
			rate = "Offline"
			color = muted
		case slices.Contains(j.Delivery.Holders, n.ID) && n.State == dm.Complete:
			rate = "✓ Verified"
			color = mint
		case n.State == dm.Waiting && n.ID != j.Origin && n.Bytes > 0 && n.Bytes == j.Device(j.Origin).Bytes:
			rate = "Caught up"
		case n.State == dm.NeedsDestination:
			rate = "blocked"
		case n.State == dm.Offered:
			rate = "approval"
		case n.State == dm.Removed:
			rate = "removed"
		case n.State != dm.Running:
			rate = clean(n.State, 12)
		}
		prefix := n.prefix
		if len([]rune(prefix)) > 9 {
			prefix = "… " + string([]rune(prefix)[len([]rune(prefix))-6:])
		}
		name := prefix + clean(n.Name, 15)
		lines[i*stride] = mark + strong(color, pad(cleanTree(name), 17)) + chunkMap(n.Progress, 0, total, w-43, color) + strong(color, right(percentage(progress(n.Progress, j.Total)), 8)) + right(rate, 14)
		if spaced && i > 0 {
			stem := strings.NewReplacer("├", "│", "└", "│", "─", " ").Replace(prefix)
			lines[i*stride-1] = dim("  " + stem)
		}
	}
}

func cleanTree(name string) string {
	if len([]rune(name)) > 16 {
		return string([]rune(name)[:15]) + "…"
	}
	return name
}

func (m model) transferScreen(l []string, w int) {
	l[0] = ends(dim("Search   ")+m.queryView(), dim(quantity(len(m.filtered), "result")+"    / edit"), w)
	l[1] = rule(w)
	j := m.job()
	if j.ID == "" {
		l[3] = dim("No transfers yet. Press / to search or paste a link.")
		return
	}
	l[2] = m.deliveryLine(j, w)
	l[3] = m.jobLine(j, w)
	percent := progress(j.Device(m.snap.Device.ID), j.Total)
	l[4] = bar(percent, w-5) + right(hot(percentage(percent)), 5)
	if j.Summary {
		l[6] = dim("Loading transfer details…")
		return
	}
	if j.Kind == "Magnet" {
		l[5] = dim(m.magnetSummary(j))
	}
	if j.Origin != "" {
		if name := j.Device(j.Origin).Name; name != "" {
			l[5] = ends(l[5], dim("Origin   ")+strong(accent, clean(name, 18)), w)
		}
	}
	l[6] = routeHeader(w)
	divider := len(l) - 5
	if len(l) >= 23 {
		divider = len(l) - 8
	}
	m.routes(l[7:divider], w, divider-7 >= len(m.tree)*2-1)
	l[divider] = rule(w)
	l[len(l)-1] = legend()
	if len(m.tree) == 0 {
		return
	}
	n := m.tree[m.peerRow()]
	// Only the origin uses the external protocol. An incoming offer has
	// no supplier yet, and reports can arrive before the parent's details.
	from := j.Kind
	if n.ID != j.Origin {
		from = "GoSync peer"
		if n.Parent == "" {
			from = "No supplier"
		} else if name := j.Device(n.Parent).Name; name != "" {
			from = name
		}
	}
	if !n.Online && !n.LastSeen.IsZero() {
		from = "offline · " + elapsed(time.Since(n.LastSeen)) + " ago"
	}
	total := chunks(j)
	verified := n.Verified.Count(0, total)
	if n.State == dm.Complete {
		verified = total
	}
	detail := size(n.Bytes) + " verified"
	if j.Total >= 0 {
		detail = fmt.Sprintf("%d / %s verified", verified, quantity(total, "chunk"))
	}
	l[divider+1] = ends(strong(text, clean(n.Name, 17))+dim("   ←   ")+strong(sky, clean(from, 20)), dim(detail), w)
	if m.detail && total > 0 {
		count := min(total, 32)
		start := max(0, min(m.zoomOffset, total-count))
		l[divider+2] = ends(chunkMap(n.Progress, start, count, count, mint), dim(fmt.Sprintf("Chunks %d–%d  ·  1 MiB", start+1, start+count)), w)
	} else {
		l[divider+2] = chunkMap(n.Progress, 0, total, w, mint)
	}
	destination := n.Destination
	if destination == "" && n.ID != m.snap.Device.ID {
		destination = "Receiver inbox"
	}
	if n.ID == j.Origin && n.ID != m.snap.Device.ID {
		destination = "Origin"
	}
	if destination != "" {
		state := n.State
		if state == dm.Complete {
			state = "Published"
		}
		if !n.Online {
			state = "Offline"
		}
		line := ends(dim("Destination   ")+strong(text, clean(destination, w-37)), dim(clean(state, 20)), w)
		if m.detail && divider+4 < len(l)-1 {
			l[divider+4] = line
		} else {
			l[divider+3] = line
		}
	}
	if divider+4 < len(l)-1 && !m.detail && n.ID == m.snap.Device.ID {
		path := j.Folder
		if j.StagingFolder != "" {
			path = "After verification → " + j.Folder
		} else if j.Path != "" {
			path = j.Path
		}
		l[divider+4] = dim(clean(path, w))
	}
	if m.detail && total > 0 && divider+4 < len(l)-1 {
		offset := max(0, min(m.zoomOffset, total-min(total, 32)))
		end := int64(min(total, offset+32)) * dm.ChunkSize
		if j.Total >= 0 {
			end = min(end, j.Total)
		}
		l[divider+3] = dim(fmt.Sprintf("Bytes %d–%d    ← →  Move range", int64(offset)*dm.ChunkSize, end-1))
	}
}
