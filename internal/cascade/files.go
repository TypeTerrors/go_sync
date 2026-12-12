package cascade

import (
	"cmp"
	"fmt"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// A file can start or end inside a chunk shared with its neighbours. Only
// credit bytes intersecting this file, including a short last chunk.
func fileProgress(p dm.Progress, offset, length int64) int {
	if p.State == dm.Complete {
		return 100
	}
	if length <= 0 {
		return -1
	}
	end := offset + length
	first, last := int(offset/dm.ChunkSize), int((end-1)/dm.ChunkSize)
	n := int64(p.Verified.Count(first, last+1)) * dm.ChunkSize
	if p.Verified.Has(first) {
		n -= offset % dm.ChunkSize
	}
	if p.Verified.Has(last) {
		n -= (int64(last)+1)*dm.ChunkSize - end
	}
	return int(100 * n / length)
}

func (m model) magnetSummary(j dm.Job) string {
	info := "Waiting for file metadata"
	if j.Total >= 0 {
		info = "1 file"
		if len(j.Files) > 1 {
			info = fmt.Sprintf("%d files", len(j.Files))
		}
	}
	if j.Origin == m.snap.Device.ID && (j.State == dm.Running || j.State == dm.Waiting) {
		info += "   ·   " + swarmCount(j.SwarmPeers)
		if j.SwarmBytes > 0 {
			info += "   ·   " + size(j.SwarmBytes) + " received"
		}
	}
	return info
}

func swarmCount(n int) string {
	if n == 1 {
		return "1 swarm peer"
	}
	return fmt.Sprintf("%d swarm peers", n)
}

func (m model) filesScreen(l []string) {
	j := m.job()
	w := m.width
	l[0] = ends(hot("Files")+"   "+strong(text, clean(j.Name, w-16)), paint(sky, j.Kind), w)
	l[1] = rule(w)
	if j.Summary {
		l[2] = dim("Loading file details…")
		return
	}
	info := j.State
	if j.Kind == "Magnet" {
		info = m.magnetSummary(j)
	}
	l[2] = ends(dim(info), strong(text, size(j.Total)), w)
	l[3] = dim("Save to    ") + clean(cmp.Or(j.Path, j.Folder), w-11)
	if j.InfoHash != "" {
		l[4] = dim("Info hash  ") + clean(j.InfoHash, w-11)
	}
	if j.Error != "" {
		l[5] = hot(clean(j.Error, w))
	}
	if j.Kind == "Magnet" && j.Total < 0 {
		l[7] = dim("File names and sizes will appear here once a peer sends metadata.")
		return
	}
	files := j.Files
	if len(files) == 0 {
		files = []dm.File{{Name: j.Name, Size: j.Total}}
	}
	local := j.Device(m.snap.Device.ID)
	limit := len(l) - 11
	start := max(0, m.fileRow-limit+1)
	l[6] = dim(pad("  NAME", w-25) + right("SIZE", 13) + right("VERIFIED", 12))
	offset := int64(0)
	for i, f := range files {
		if i >= start+limit {
			break
		}
		if i >= start {
			prefix := "  "
			if i == m.fileRow {
				prefix = "› "
			}
			pct := fileProgress(local, offset, f.Size)
			row := pad(prefix+clean(f.Name, w-28), w-25) + right(size(f.Size), 13) + right(percentage(pct), 12)
			if i == m.fileRow {
				row = label(highlight, accent, row)
			}
			l[7+i-start] = row
		}
		offset += f.Size
	}
	l[len(l)-3] = rule(w)
	l[len(l)-2] = ends(strong(text, clean(files[m.fileRow].Name, w-16)), dim(fmt.Sprintf("%d of %d", m.fileRow+1, len(files))), w)
	if j.Digest != "" {
		l[len(l)-1] = dim("SHA-256 " + j.Digest)
	}
}
