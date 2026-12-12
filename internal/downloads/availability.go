package downloads

import (
	"errors"
	"os"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// Losing a completed file never schedules recovery or broadcasts a delete.
// A missing mount must not be confused with a deliberate local removal.
func (j *job) inspectPublished(full bool) {
	j.mu.Lock()
	if j.rec.State != dm.Complete || j.payload == nil {
		j.mu.Unlock()
		return
	}
	p, id, size := j.payload, j.rec.PublishedID, j.rec.Header.Total
	start, end := j.inspectNext, len(p.files)
	// Bound metadata traffic from idle services. Check every file before
	// resending or clearing an issue. Proofs independently check all files.
	if full || j.issue != "" {
		start = 0
	} else {
		if start >= end {
			start = 0
		}
		end = min(end, start+64)
	}
	j.mu.Unlock()

	err := p.checkPublished(id, size, start, end)
	issue := ""
	switch {
	case errors.Is(err, errFolder):
		issue = dm.Unavailable
	case errors.Is(err, os.ErrNotExist):
		issue = dm.Removed
	case err != nil:
		issue = dm.Unavailable
	}
	j.mu.Lock()
	if j.payload == p && j.rec.State == dm.Complete {
		j.issue, j.inspectNext = issue, end
	}
	j.mu.Unlock()
}

func (p *payload) checkPublished(id diskID, size int64, start, end int) error {
	root, err := p.root(false)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(p.base)
	if err != nil {
		return err
	}
	actual, err := identityOfEntry(info)
	if err != nil || id != (diskID{}) && actual != id || info.IsDir() != (len(p.files) > 0) {
		return errNotPublished
	}
	if len(p.files) == 0 && info.Size() != size {
		return errNotPublished
	}
	for i := start; i < end; i++ {
		child, err := root.Lstat(p.name(i))
		if err != nil {
			return err
		}
		if !privateFile(child) || child.Size() != p.files[i].Size {
			return errNotPublished
		}
	}
	return nil
}

func (m *Manager) monitorFiles() {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-t.C:
			for _, j := range m.list() {
				if m.ctx.Err() != nil {
					return
				}
				j.inspectPublished(false)
			}
		}
	}
}

// Retry delivery is a deliberate re-offer of a previous local download.
// It never fetches the source URL, changes targets or publishes other jobs.
func (j *job) canResendLocked() bool {
	r := j.rec
	return j.history && r.State == dm.Complete && j.issue == "" && !r.Private && !j.host.cfg.Private &&
		len(r.Key) != 0 && r.Header.Origin == j.host.cfg.Device.ID && j.host.sameNetwork(r.Header)
}

func (j *job) resend() error {
	j.control.Lock()
	defer j.control.Unlock()
	j.inspectPublished(true)
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.canResendLocked() {
		return errors.New("cannot share this copy on the current network")
	}
	j.rec.Shared = true
	if err := j.saveLocked(); err != nil {
		return err
	}
	j.history, j.loaded = false, false
	j.offerUntil = time.Now().Add(15 * time.Second)
	return nil
}
