package downloads

import (
	"sort"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// Activity takes one small snapshot under each job's mutex. A job has a
// single report per receiver even if several relays forwarded that report.
func (m *Manager) Activity() dm.Activity {
	a := dm.Activity{Device: m.device(), Peers: m.peers(), Folder: m.current().Inbox.Folder, Up: m.upload.rate()}
	a.Device.LastSeen = time.Now()
	jobs := m.list()
	// Created is fixed for the lifetime of a job.
	created := make(map[string]time.Time, len(jobs))
	for _, j := range jobs {
		j.mu.Lock()
		h := j.rec.Header
		row := dm.ActivityJob{ID: j.id, Name: h.Name, Origin: h.Origin, State: j.rec.State, Bytes: j.local.Bytes, Total: h.Total}
		row.Delivery = j.deliveryLocked(time.Now())
		if row.State == dm.Complete && j.issue != "" {
			row.State, row.Bytes = j.issue, 0
		}
		created[j.id] = j.rec.Created
		if dm.Active(row.State) {
			a.Active++
		}
		if row.State == dm.Running {
			a.Down += j.rate.rate()
		}
		for id, r := range j.remote {
			if id == h.Origin {
				continue
			}
			row.Copies++
			switch {
			case r.progress.State == dm.Complete:
				row.Ready++
			case time.Since(r.seen) > offlineAfter:
				row.Offline++
			case dm.NeedsAttention(r.progress.State):
				row.Pending++
			case dm.Active(r.progress.State):
				row.Mirroring++
			}
		}
		j.mu.Unlock()
		a.Mirroring += row.Mirroring
		if row.Pending > 0 || dm.NeedsAttention(row.State) {
			a.Attention++
		}
		a.Jobs = append(a.Jobs, row)
	}
	sort.Slice(a.Jobs, func(i, k int) bool { return created[a.Jobs[i].ID].After(created[a.Jobs[k].ID]) })
	return a
}
