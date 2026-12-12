package downloads

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"path/filepath"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// A local selection is authoritative. Never accept a remote path through
// this endpoint or an unconfirmed request to relocate published content.
func (j *job) move(ctx context.Context, req dm.Request) error {
	if req.Folder != "" {
		if len(req.Destinations) != 0 {
			return errors.New("choose a local folder or a remote destination")
		}
		j.mu.Lock()
		old := j.rec
		j.mu.Unlock()
		if (old.State == dm.Complete || old.publishedMove()) && !req.Confirm {
			return errors.New("confirm the move on this device")
		}
		if old.FinalName != "" && overlaps(filepath.Join(old.Folder, old.FinalName), req.Folder) && req.Folder != old.Folder {
			// The destination may be an ancestor of the old folder, but
			// cannot be inside the payload that is about to move.
			rel, err := filepath.Rel(filepath.Join(old.Folder, old.FinalName), req.Folder)
			if err == nil && filepath.IsLocal(rel) {
				return errors.New("choose a folder outside this download")
			}
		}
		loc, err := j.host.bind(location{Folder: req.Folder, Label: "Local folder"}, true, 0)
		if err != nil {
			return err
		}
		return j.setLocation(ctx, loc, "", req.Confirm)
	}
	if len(req.Destinations) != 1 {
		return errors.New("choose one device and location")
	}
	j.control.Lock()
	defer j.control.Unlock()
	j.mu.Lock()
	active := j.rec.State != dm.Canceled && len(j.rec.Signature) > 0
	j.mu.Unlock()
	if !active {
		return errors.New("wait for the download to reach this receiver")
	}
	for peer, d := range req.Destinations {
		a, err := j.requestChoice(ctx, peer, d, true)
		if err != nil {
			return err
		}
		j.mu.Lock()
		defer j.mu.Unlock()
		j.rec.Routes = maps.Clone(j.rec.Routes)
		if j.rec.Routes == nil {
			j.rec.Routes = map[string]dm.Choice{}
		}
		if d.ID == "" {
			delete(j.rec.Routes, peer)
		} else {
			d.Label = a.Label
			j.rec.Routes[peer] = d
		}
		// A reservation applies only before admission. The new route
		// is now acknowledged by the active job itself.
		delete(j.rec.Receipts, peer)
		return j.saveLocked()
	}
	return nil
}

func (j *job) setLocation(ctx context.Context, to location, sender string, confirmed bool) error {
	j.control.Lock()
	defer j.control.Unlock()
	j.mu.Lock()
	r := j.rec
	j.mu.Unlock()
	remote := sender != ""
	if remote && (r.Private || !j.host.sameNetwork(r.Header) || r.OwnerChoice || sender != r.Header.Origin || len(r.Key) != 0 || r.Unresolved) {
		return errors.New("receiver controls this destination")
	}
	published := r.State == dm.Complete || r.publishedMove()
	if published && (remote || !confirmed) {
		return errors.New("a finished copy can only be moved locally after confirmation")
	}
	if r.State == dm.Canceled || r.State == dm.NeedsDestination || r.State == dm.Moving || r.State == dm.Verifying {
		return errors.New("cannot change destination at this stage")
	}
	if r.Move != nil && r.Move.Candidate != "" {
		// A disconnect after the journal write need not lock the user
		// into that drive. Only switch away if the original still exists
		// and no exclusive rename to the requested name has succeeded.
		j.mu.Lock()
		p := j.storage(r.FinalName)
		j.mu.Unlock()
		if id, err := p.stamp(); err != nil || id != r.Move.SourceID {
			return errors.New("retry the interrupted publication first")
		}
		if id, err := p.at(r.Move.Target, r.Move.Candidate).stamp(); err == nil && id == r.Move.Token {
			return errors.New("retry the interrupted publication first")
		}
	}
	if r.Previous != nil {
		return errors.New("finish the previous move before starting another")
	}
	if r.State == dm.Offered && !remote {
		return errors.New("accept the offer with your chosen folder first")
	}
	if published && to.Volume == r.Assigned.Volume {
		return errors.New("this file is already in that folder")
	}
	if r.Assigned.Volume != (diskID{}) && r.Assigned.Volume.Device != to.Volume.Device {
		if _, err := j.host.bind(to, false, r.Header.Total); err != nil {
			return err
		}
	}
	restart := r.State == dm.NeedsFolder || r.State == dm.Complete
	if restart {
		j.halt()
	}
	if r.State == dm.NeedsFolder && !published && !remote && (r.Unresolved || r.Header.Total < 0 || len(r.Header.Digest) == 0 || r.Checkpoint == nil || r.Checkpoint.Bytes != r.Header.Total) {
		return j.relocatePartial(ctx, to)
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	// Publication may have started while we were checking the disk.
	if !restart && (j.rec.State == dm.Verifying || j.rec.State == dm.Moving || j.rec.State == dm.Complete || j.rec.State == dm.NeedsDestination || j.rec.State == dm.NeedsFolder) {
		return errors.New("publication already started")
	}
	before := j.rec
	if to.Volume == j.rec.Assigned.Volume || remote && to.ID == "" && to.Folder == j.rec.Assigned.Folder {
		j.rec.Move = nil
	} else {
		j.rec.Move = newMove(to, published)
	}
	if !remote {
		j.rec.OwnerChoice = true
	}
	if restart {
		j.rec.State = dm.Queued
		j.rec.Error = ""
	}
	if err := j.saveLocked(); err != nil {
		j.rec = before
		return err
	}
	if restart {
		j.start()
	}
	return nil
}

// A failed writer may have no mounted source. Salvage every readable sealed
// range into a new private stage before switching. Missing ranges can be
// fetched again. Never delete a partial from an unverified volume.
func (j *job) relocatePartial(ctx context.Context, to location) error {
	j.mu.Lock()
	r, old, bits := j.rec, j.storage(""), j.local.Verified
	j.mu.Unlock()
	stage := ".gosync-local-" + rand.Text()
	next := old.at(to, stage)
	if len(r.Signature) > 0 {
		if err := next.prepare(); err != nil {
			return folderError(err)
		}
		buf := make([]byte, dm.ChunkSize)
		for i := 0; r.Header.chunkLength(i) > 0; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !bits.Has(i) {
				continue
			}
			part := buf[:r.Header.chunkLength(i)]
			if _, err := old.checked(r.Header, i, part); err != nil {
				continue
			}
			if err := next.writeAt(part, int64(i)*dm.ChunkSize, true); err != nil {
				return folderError(err)
			}
			if _, err := next.checked(r.Header, i, part); err != nil {
				return folderError(err)
			}
		}
		if err := next.syncTree(); err != nil {
			return folderError(err)
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.rec.Assigned, j.rec.Folder, j.rec.Stage = to, to.Folder, stage
	j.rec.FinalName, j.rec.Error, j.rec.State = "", "", dm.Queued
	j.rec.Move, j.rec.OwnerChoice, j.rec.Unresolved = nil, true, false
	if err := j.saveLocked(); err != nil {
		j.rec = r
		return err
	}
	// Only remove a private stage when it was empty. Non-empty, offline
	// or unreadable originals stay available for local recovery.
	if r.Assigned.Volume != (diskID{}) {
		if root, err := old.root(true); err == nil {
			if info, err := root.Lstat(old.base); err == nil && (info.IsDir() || info.Size() == 0 && info.Mode().IsRegular()) {
				_ = root.Remove(old.base)
			}
			root.Close()
		}
	}
	j.payload = next
	j.start()
	return nil
}
