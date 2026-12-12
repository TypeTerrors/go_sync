package downloads

import (
	"errors"
	"os"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// Losing a completed file never schedules recovery or broadcasts a delete.
// A missing mount must not be confused with a deliberate local removal.
func (j *job) inspectPublished() {
	j.mu.Lock()
	p, id := j.payload, j.rec.PublishedID
	check := j.rec.State == dm.Complete && p != nil
	j.mu.Unlock()
	if !check {
		return
	}

	issue := ""
	actual, err := p.stamp()
	switch {
	case errors.Is(err, errFolder):
		issue = dm.Unavailable
	case errors.Is(err, os.ErrNotExist):
		issue = dm.Removed
	case err != nil || id != (diskID{}) && actual != id:
		issue = dm.Unavailable
	}
	j.mu.Lock()
	if j.payload == p && j.rec.State == dm.Complete {
		j.issue = issue
	}
	j.mu.Unlock()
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
				j.inspectPublished()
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
	j.inspectPublished()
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
