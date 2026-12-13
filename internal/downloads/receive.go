package downloads

import (
	"context"
	"errors"
	"math/bits"
	"sort"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/servers"
	pb "github.com/TypeTerrors/go_sync/proto"
)

func missing(local, remote dm.Map, offset int) int {
	for i := offset / 8; i < len(remote); i++ {
		available := remote[i]
		if i < len(local) {
			available &^= local[i]
		}
		if available != 0 {
			return i*8 + bits.TrailingZeros8(available)
		}
	}
	return -1
}

type candidate struct {
	id       string
	source   *link
	index    int
	deferred bool
}

func (j *job) choose(prefix int, fallback bool, cooldown map[string]time.Time) candidate {
	h := j.rec.Header
	members := []string{}
	reachable := map[string]bool{}
	for _, p := range j.host.peers() {
		if p.Online && p.Mode != "off" && h.eligible(p.ID) {
			members = append(members, p.ID)
			reachable[p.ID] = true
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	var options []candidate
	for id, r := range j.remote {
		if time.Since(r.seen) > offlineAfter {
			continue
		}
		members = append(members, id)
		p := r.progress
		if r.direct == nil || time.Now().Before(cooldown[id]) || p.State == dm.Failed || p.State == dm.Paused {
			continue
		}
		index := missing(j.local.Verified, p.Verified, prefix)
		if p.State == dm.Complete && p.Bytes == h.Total {
			index = prefix
		}
		if index >= 0 && h.chunkLength(index) > 0 {
			options = append(options, candidate{id: id, source: r.direct, index: index})
		}
	}
	preferred := servers.RelayParent(j.host.cfg.Device.ID, h.Origin, members, j.host.cfg.Fanout)
	for _, o := range options {
		if o.id == preferred {
			return o
		}
	}
	// The preferred parent may only be visible via a relay. Keep using a
	// working fallback until the preferred parent can actually serve data.
	// Repeating the grace period on every chunk would cap a whole branch.
	for _, o := range options {
		if o.id == j.local.Parent {
			return o
		}
	}
	if len(options) > 0 && (fallback || !reachable[preferred] || time.Now().Before(cooldown[preferred])) {
		sort.Slice(options, func(i, k int) bool {
			if options[i].index == options[k].index {
				return options[i].id < options[k].id
			}
			return options[i].index < options[k].index
		})
		return options[0]
	}
	return candidate{deferred: len(options) > 0}
}

func (j *job) pull(ctx context.Context, c candidate) error {
	timeout, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	release, err := j.host.cfg.Budget.AcquireDownload(timeout)
	if err != nil {
		return err
	}
	defer release()
	ref := &pb.DownloadRef{Job: j.id, Generation: j.rec.Header.Generation, Index: uint32(c.index)}
	j.mu.Lock()
	j.local.Parent = c.id
	j.rec.State = dm.Running
	j.mu.Unlock()
	j.markReceiving(c.index)
	defer j.markReceiving(-1)
	result, err := c.source.client.ReadChunk(timeout, ref)
	if err != nil || len(result.Data) != j.rec.Header.chunkLength(c.index) {
		return errBadChunk
	}
	return j.seal(c.index, result.Data, result.Signature, false)
}

func (j *job) receive(ctx context.Context) error {
	last := time.Now()
	var deferredSince time.Time
	cooldown := map[string]time.Time{}
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	prefix := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		j.mu.Lock()
		change := j.next
		j.next = nil
		j.mu.Unlock()
		if change != nil {
			if change.header.Generation != j.rec.Header.Generation {
				prefix = 0
			}
			if err := j.prepare(change.header, change.signature, ""); err != nil {
				return err
			}
		}
		if len(j.rec.Header.Digest) > 0 && j.local.Bytes == j.rec.Header.Total {
			return j.finish(ctx)
		}
		for j.local.Verified.Has(prefix) {
			prefix++
		}
		// Give the preferred parent a chance to pull newly available data.
		// Time spent waiting on the original download is not relay latency.
		c := j.choose(prefix, !deferredSince.IsZero() && time.Since(deferredSince) > 1800*time.Millisecond, cooldown)
		if !c.deferred {
			deferredSince = time.Time{}
		} else if deferredSince.IsZero() {
			deferredSince = time.Now()
		}
		if c.source != nil {
			err := j.pull(ctx, c)
			if errors.Is(err, errBadChunk) {
				cooldown[c.id] = time.Now().Add(3 * time.Second)
				j.mu.Lock()
				j.rec.State, j.rec.Error = dm.Waiting, "Chunk unavailable, retrying"
				j.mu.Unlock()
				continue
			}
			if err != nil {
				return err
			}
			last = time.Now()
			continue
		}
		if time.Since(last) > time.Second {
			j.mu.Lock()
			j.rec.State = dm.Waiting
			j.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		case <-j.wake:
		}
	}
}
