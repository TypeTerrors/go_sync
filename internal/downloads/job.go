package downloads

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/statefile"
)

// Only Header and Signature cross the network. The original URL, validators,
// device-local paths and signing key stay in the private state directory.
type record struct {
	CheckZIP                  bool                 `json:",omitempty"`
	ReviewZIP                 bool                 `json:",omitempty"`
	Shared                    bool                 `json:",omitempty"`
	PublishedID               diskID               `json:",omitzero"`
	CatchUp                   map[string]string    `json:",omitempty"`
	Archive                   bool                 `json:",omitempty"`
	Move                      *moveIntent          `json:",omitempty"`
	Previous                  *previousCopy        `json:",omitempty"`
	OwnerChoice               bool                 `json:",omitempty"`
	Routes                    map[string]dm.Choice `json:",omitempty"`
	Receipts                  map[string]receipt   `json:",omitempty"`
	Unresolved                bool                 `json:",omitempty"`
	Assigned                  location             `json:",omitzero"`
	Private                   bool                 `json:",omitempty"`
	OpenPeers                 []string             `json:",omitempty"`
	Header                    manifest
	Signature                 []byte
	Key                       ed25519.PrivateKey
	Source, Folder, Validator string
	State, Error              string
	Created                   time.Time
	// Recorded before publishing so a crash after rename can be recovered.
	FinalName string
	Parent    string
	Stage     string
	// Last checked state for display while the worker is stopped. Resume
	// always revalidates the on-disk proofs before serving any bytes.
	Checkpoint *checkpoint `json:",omitempty"`
}

type checkpoint struct {
	Verified          dm.Map
	Bytes, SwarmBytes int64
}

type signedHeader struct {
	header    manifest
	signature []byte
}

type job struct {
	offerUntil    time.Time
	validationMu  sync.Mutex
	validation    [sha256.Size]byte    // fingerprint of last verified published bytes and proofs
	confirmations map[string]time.Time // guarded by mu
	lastProbe     time.Time
	probing       bool
	loaded        bool
	issue         string
	inspectNext   int
	host          *Manager
	id            string
	// Control operations are serialized separately from snapshots. Exactly
	// one worker writes the payload and transitions its generation at a time.
	control sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}

	mu         sync.Mutex
	rec        record
	history    bool // loaded from an earlier interactive session, protected by mu
	payload    *payload
	local      dm.Progress
	rate       meter
	swarmPeers int
	swarmBytes int64
	remote     map[string]report
	next       *signedHeader
	wake       chan struct{}
}

func (m *Manager) newJob(r record) *job {
	if r.Stage == "" {
		r.Stage = ".gosync-local-" + rand.Text()
	}
	return &job{host: m, id: fingerprint(r.Header.Key), rec: r, local: dm.Progress{Peer: m.cfg.Device},
		remote: make(map[string]report), wake: make(chan struct{}, 1)}
}

func (j *job) recordPath() string { return filepath.Join(j.host.cfg.StateDir, j.id+".json") }
func (j *job) saveLocked() error {
	j.rec.Parent = j.local.Parent
	j.rec.Checkpoint = nil
	if j.rec.State == dm.Paused || j.rec.State == dm.Failed || j.rec.State == dm.NeedsFolder {
		j.rec.Checkpoint = &checkpoint{slices.Clone(j.local.Verified), j.local.Bytes, j.swarmBytes}
	}
	return statefile.Write(j.recordPath(), j.rec)
}

func (h manifest) validStoredSignature(signature []byte) bool {
	data, err := h.encode()
	return err == nil && ed25519.Verify(h.Key, data, signature)
}

func validOutputName(name string) bool {
	return name != "." && filepath.IsLocal(name) && filepath.Base(name) == name
}

func (m *Manager) load(id string) (*job, error) {
	var r record
	b, err := os.ReadFile(filepath.Join(m.cfg.StateDir, id+".json"))
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	if fingerprint(r.Header.Key) != id || len(r.Header.Key) != ed25519.PublicKeySize {
		return nil, errors.New("bad public key")
	}
	if len(r.Key) > 0 && (len(r.Key) != ed25519.PrivateKeySize || !bytes.Equal(r.Key[32:], r.Header.Key)) {
		return nil, errors.New("bad signing key")
	}
	if len(r.Signature) > 0 && !r.Header.validStoredSignature(r.Signature) {
		return nil, errors.New("invalid stored manifest")
	}
	if r.Assigned.Folder != "" && r.Folder != r.Assigned.Folder {
		// Before pinning, older origins saved the raw default (e.g. /tmp)
		// beside its validated path (/private/tmp on macOS). Only accept
		// that exact direction for an unbound, unpublished default inbox.
		unbound := location{Folder: r.Assigned.Folder, Label: "Default inbox"}
		if r.Assigned != unbound || len(r.Key) == 0 || r.Header.Origin != m.cfg.Device.ID ||
			len(r.Signature) != 0 || r.Move != nil || r.FinalName != "" || r.State == dm.Complete {
			return nil, errors.New("inconsistent saved destination")
		}
		folder, err := m.destination(r.Assigned.Folder)
		if err != nil || folder != r.Folder {
			return nil, errors.New("inconsistent saved destination")
		}
		r.Assigned.Folder = folder
	}
	if r.FinalName != "" && !validOutputName(r.FinalName) {
		return nil, errors.New("invalid output name")
	}
	if r.Stage != "" && (!strings.HasPrefix(r.Stage, ".gosync-local-") || filepath.Base(r.Stage) != r.Stage) {
		return nil, errors.New("invalid staging name")
	}
	if err := checkMove(r); err != nil {
		return nil, err
	}
	j := m.newJob(r)
	j.loaded = !dm.Active(r.State)
	j.local.Parent = r.Parent
	if p := r.Checkpoint; p != nil && (r.State == dm.Paused || r.State == dm.Failed || r.State == dm.NeedsFolder) {
		j.local.Verified, j.local.Bytes, j.swarmBytes = slices.Clone(p.Verified), p.Bytes, p.SwarmBytes
	}
	if r.State == dm.Complete || r.publishedMove() {
		j.payload = j.storage(r.FinalName)
		j.local.Bytes = r.Header.Total
		for i := 0; r.Header.chunkLength(i) > 0; i++ {
			j.local.Verified.Set(i)
		}
	}
	j.inspectPublished(false)
	return j, nil
}

func (j *job) storage(base string) *payload {
	name := fmt.Sprintf("%s-%d", j.id, j.rec.Header.Generation)
	if base == "" {
		base = j.rec.Stage
	}
	p := newPayload(j.rec.Folder, base, filepath.Join(j.host.cfg.StateDir, name+".proofs"), j.rec.Header.Files)
	p.volume = j.rec.Assigned.Volume
	return p
}

func (j *job) localLocked() dm.Progress {
	p := j.local
	p.Peer = j.host.device()
	p.State = j.rec.State
	p.Destination = j.rec.destination().Label
	if p.State == dm.Complete {
		// Complete implies the full interval. This keeps old downloads
		// from repeatedly transmitting identical all-ones bitmaps.
		p.Verified, p.Receiving = nil, nil
	} else {
		p.Verified = slices.Clone(p.Verified)
		p.Receiving = slices.Clone(p.Receiving)
	}
	p.LastSeen = time.Now()
	if p.State == dm.Running {
		p.Rate = j.rate.rate()
	}
	return p
}

func (j *job) snapshot() dm.Job { return j.view(true) }

func (j *job) view(detail bool) dm.Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	r, h := j.rec, j.rec.Header
	s := dm.Job{History: j.history, ID: j.id, Name: h.Name, Origin: h.Origin, Kind: h.Kind, Total: h.Total, State: r.State, Error: r.Error, Created: r.Created,
		SwarmPeers: j.swarmPeers, Digest: hex.EncodeToString(h.Digest)}
	s.ReviewZIP = r.ReviewZIP
	s.Delivery = j.deliveryLocked(time.Now())
	s.CanResend = j.canResendLocked()
	s.Folder = r.destination().Folder
	s.ReceiverChoice = r.OwnerChoice
	if r.Move != nil {
		s.StagingFolder = r.Folder
		s.MovingPublished = r.publishedMove()
	}
	if r.FinalName != "" && (r.State == dm.Complete || r.publishedMove()) {
		s.Path = filepath.Join(r.Folder, r.FinalName)
	}
	if r.State == dm.Complete && j.issue != "" {
		s.State = j.issue
	}
	if !detail {
		s.Summary = true
		p := dm.Progress{Peer: j.local.Peer, State: r.State, Bytes: j.local.Bytes}
		if r.State == dm.Running {
			p.Rate = j.rate.rate()
		}
		if s.State != r.State {
			p.State, p.Bytes = s.State, 0
		}
		s.Progress = []dm.Progress{p}
		return s
	}
	s.Targets = slices.Clone(h.Targets)
	s.Destinations = maps.Clone(r.Routes)
	s.Files = h.Files
	s.Progress = []dm.Progress{j.localLocked()}
	if s.State != r.State {
		s.Progress[0].State, s.Progress[0].Bytes = s.State, 0
	}
	if h.Kind == "Magnet" && r.Source != "" {
		s.InfoHash = catalog.InfoHash(r.Source)
		s.SwarmBytes = max(j.local.Bytes, j.swarmBytes)
	}
	for _, peer := range j.remote {
		p := peer.progress
		p.Online = time.Since(peer.seen) < offlineAfter
		if !p.Online {
			p.Rate = 0
			p.Receiving = nil
		}
		if p.Destination == "" {
			p.Destination = r.Routes[p.ID].Label
		}
		s.Progress = append(s.Progress, p)
	}
	sort.Slice(s.Progress, func(a, b int) bool { return s.Progress[a].ID < s.Progress[b].ID })
	return s
}

func (j *job) start() {
	switch j.rec.State {
	case dm.Complete:
		if j.rec.Previous == nil {
			return
		}
	case dm.Canceled, dm.Paused, dm.Failed, dm.Offered, dm.NeedsFolder, dm.NeedsDestination:
		return
	}
	ctx, cancel := context.WithCancel(j.host.ctx)
	j.cancel = cancel
	j.done = make(chan struct{})
	go func() {
		defer close(j.done)
		err := j.run(ctx)
		j.mu.Lock()
		defer j.mu.Unlock()
		j.local.Receiving = nil
		j.swarmPeers = 0
		if err != nil && ctx.Err() == nil && j.rec.State != dm.Complete {
			j.rec.State = dm.Failed
			if errors.Is(err, errUnexpectedZIP) {
				j.rec.State = dm.Paused
				j.rec.ReviewZIP = true
			} else if errors.Is(err, errReservation) {
				j.rec.State = dm.NeedsDestination
			} else if storageError(err) {
				j.rec.State = dm.NeedsFolder
			}
			j.rec.Error = err.Error()
			if saveErr := j.saveLocked(); saveErr != nil {
				j.rec.Error += "; " + saveErr.Error()
			}
		}
	}()
}

func (j *job) stop() {
	j.control.Lock()
	defer j.control.Unlock()
	j.halt()
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.host.cfg.Lifetime.Temporary() && !j.history && dm.Active(j.rec.State) {
		// Keep proofs and a display checkpoint. Reopening the TUI must
		// never silently restart yesterday's upstream download.
		j.rec.State = dm.Paused
		_ = j.saveLocked()
	} else if j.local.Parent != j.rec.Parent {
		_ = j.saveLocked()
	}
}
func (j *job) halt() {
	if j.cancel != nil {
		j.cancel()
		<-j.done
		j.cancel = nil
	}
}

func (j *job) action(req dm.Request) error {
	action := req.Action
	j.control.Lock()
	defer j.control.Unlock()
	j.mu.Lock()
	state := j.rec.State
	publishedMove := j.rec.publishedMove()
	j.mu.Unlock()
	if action == "cancel" && publishedMove {
		return errors.New("the original is published, retry the move or choose another destination")
	}
	var next string
	switch {
	case action == "cancel" && state != dm.Complete && state != dm.Canceled:
		next = dm.Canceled
	case action == "pause" && (state == dm.Running || state == dm.Queued || state == dm.Waiting || state == dm.Verifying):
		next = dm.Paused
	case action == "resume" && (state == dm.Paused || state == dm.Failed || state == dm.NeedsFolder || state == dm.NeedsDestination):
		next = dm.Queued
	case action == "accept" && state == dm.Offered:
		next = dm.Queued
	default:
		return fmt.Errorf("cannot %s a %s download", action, state)
	}
	j.halt()
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.rec.State == dm.Complete {
		return errors.New("download already complete")
	}
	if d := j.rec.destination(); action == "accept" && req.Folder == "" && d.ID != "" {
		if _, err := j.host.allowed(j.rec.Header.Origin, d.ID, d.Revision); j.rec.Unresolved || err != nil {
			return errors.New("destination changed, select a local folder")
		}
	}
	if req.Folder != "" {
		if action != "accept" {
			return errors.New("assign a folder when accepting an offer")
		}
		loc, err := j.host.bind(location{Folder: req.Folder, Label: "Local folder"}, true, j.rec.Header.Total)
		if err != nil {
			return err
		}
		j.rec.Assigned = loc
		j.rec.Folder = loc.Folder
		j.rec.Unresolved = false
		j.rec.OwnerChoice = true
		j.rec.Move = nil
	}
	if j.rec.ReviewZIP {
		switch next {
		case dm.Queued:
			if !req.Confirm {
				return errors.New("unexpected ZIP from search, review it before resuming or use resume ID --confirm")
			}
			j.rec.CheckZIP = false
		case dm.Paused:
			return nil
		}
		j.rec.ReviewZIP = false
	}
	j.rec.State = next
	j.rec.Error = ""
	if next == dm.Canceled {
		j.local = dm.Progress{Peer: j.host.cfg.Device}
		j.swarmBytes = 0
	}
	if err := j.saveLocked(); err != nil {
		j.rec.State = dm.Failed
		j.rec.Error = err.Error()
		return err
	}
	if next == dm.Queued {
		j.history = false
		j.loaded = false
		j.start()
	}
	if next == dm.Canceled && state != dm.Offered {
		_ = os.Remove(j.infoPath())
		return j.discardStage()
	}
	return nil
}

// Only the private stage for this exact job and generation can be removed.
func (j *job) discardStage() error {
	if j.rec.Folder == "" {
		return nil
	}
	stage := j.storage("")
	if j.rec.Assigned.Volume != (diskID{}) || len(j.rec.Signature) > 0 && j.rec.State != dm.Canceled {
		root, err := stage.root(true)
		if err != nil {
			return err
		}
		defer root.Close()
		if err = root.RemoveAll(stage.base); err != nil {
			return err
		}
	}
	if err := os.Remove(stage.proofs); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Pin the original local choice before any writer starts. A restart,
// a new default or an unavailable mount cannot silently redirect a job.
func (j *job) pinLocked(need int64) error {
	if j.rec.Unresolved {
		return folderError(errors.New("select a local folder for this copy"))
	}
	loc := j.rec.Assigned
	if loc.Folder == "" {
		loc.Folder = j.rec.Folder
	}
	var err error
	if loc.Label == "Default inbox" && loc.Volume == (diskID{}) {
		loc, err = j.host.inbox(loc, need)
	} else {
		loc, err = j.host.bind(loc, true, need)
	}
	if err != nil {
		return err
	}
	if j.rec.Assigned != loc {
		j.rec.Assigned = loc
		j.rec.Folder = loc.Folder
		return j.saveLocked()
	}
	return nil
}

func (j *job) run(ctx context.Context) error {
	if done, err := j.recoverMove(ctx); done || err != nil {
		return err
	}
	j.mu.Lock()
	reserve := len(j.rec.Routes) > 0 && len(j.rec.Signature) == 0
	j.mu.Unlock()
	if reserve {
		if err := j.reserveAll(ctx); err != nil {
			return err
		}
	}
	j.mu.Lock()
	need := int64(0)
	if len(j.rec.Signature) > 0 && j.rec.FinalName == "" {
		if _, err := os.Lstat(filepath.Join(j.rec.Folder, j.rec.Stage)); os.IsNotExist(err) {
			need = max(0, j.rec.Header.Total)
		}
	}
	isMove := j.rec.publishedMove()
	var err error
	if !isMove {
		err = j.pinLocked(need)
	}
	j.mu.Unlock()
	if err != nil {
		return err
	}
	if isMove {
		return j.finish(ctx)
	}
	if len(j.rec.Signature) > 0 {
		if err := j.restore(ctx); err != nil {
			return err
		}
		if j.rec.State == dm.Complete {
			return nil
		}
		if len(j.rec.Header.Digest) > 0 && j.local.Bytes == j.rec.Header.Total {
			return j.finish(ctx)
		}
	}
	if len(j.rec.Key) == 0 {
		return j.receive(ctx)
	}
	release, err := j.host.cfg.Budget.AcquireDownload(ctx)
	if err != nil {
		return err
	}
	defer release()
	switch j.rec.Header.Kind {
	case "Magnet":
		err = j.magnet(ctx)
	case "File":
		err = j.copyFile(ctx)
	default:
		err = j.http(ctx)
	}
	if err != nil {
		return err
	}
	return j.finish(ctx)
}

var errUnexpectedZIP = errors.New("Unexpected ZIP from search")

// Set up a new stage before advertising a description. On upstream change
// restart with a higher generation, so old verified ranges cannot leak in.
func (j *job) prepare(h manifest, signature []byte, validator string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	data, err := h.encode()
	if err != nil {
		return err
	}
	// A catalog title and magnet display name are unverified. Check the
	// resolved name before signing, advertising or opening payload storage.
	if j.rec.CheckZIP && len(j.rec.Signature) == 0 && len(h.Files) == 0 && strings.EqualFold(filepath.Ext(h.Name), ".zip") {
		j.rec.Header = h
		return errUnexpectedZIP
	}
	if err = j.pinLocked(max(0, h.Total-j.local.Bytes)); err != nil {
		return err
	}
	if len(j.rec.Key) > 0 {
		signature = ed25519.Sign(j.rec.Key, data)
	}
	if len(j.rec.Signature) > 0 && h.Generation != j.rec.Header.Generation {
		if err = j.discardStage(); err != nil {
			return err
		}
		j.rec.Stage = ".gosync-local-" + rand.Text()
		j.local = dm.Progress{Peer: j.host.cfg.Device}
		j.remote = map[string]report{}
		j.confirmations = nil
		j.rec.PublishedID = diskID{}
	}
	j.rec.Header = h
	j.rec.Signature = signature
	j.rec.Validator = validator
	j.rec.State = dm.Running
	j.rec.Error = ""
	j.rec.FinalName = ""
	j.payload = j.storage("")
	if err = j.saveLocked(); err != nil {
		return err
	}
	return folderError(j.payload.prepare())
}

func (j *job) restore(ctx context.Context) error {
	j.mu.Lock()
	j.rec.State = dm.Verifying
	j.local = dm.Progress{Peer: j.host.cfg.Device, Parent: j.rec.Parent}
	stage := j.storage("")
	j.payload = stage
	h := j.rec.Header
	final := j.rec.FinalName
	j.mu.Unlock()
	if final != "" && len(h.Digest) > 0 {
		if _, err := os.Stat(filepath.Join(stage.folder, stage.base)); os.IsNotExist(err) {
			published := j.storage(final)
			sum, err := published.digest(ctx, h)
			if err != nil || !bytes.Equal(sum, h.Digest) {
				return errors.New("published download could not be verified")
			}
			j.mu.Lock()
			defer j.mu.Unlock()
			j.payload = published
			j.rec.State = dm.Complete
			j.rec.PublishedID, err = published.stamp()
			if err != nil {
				return err
			}
			j.local.Bytes = h.Total
			for i := 0; h.chunkLength(i) > 0; i++ {
				j.local.Verified.Set(i)
			}
			return j.saveLocked()
		}
	}
	if err := stage.prepare(); err != nil {
		return folderError(err)
	}
	info, err := os.Stat(stage.proofs)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	buf := make([]byte, dm.ChunkSize)
	for i := 0; int64(i+1)*proofSize <= info.Size() && h.chunkLength(i) > 0; i++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		n := h.chunkLength(i)
		if _, err := stage.checked(h, i, buf[:n]); err == nil {
			j.mu.Lock()
			j.local.Verified.Set(i)
			j.local.Bytes += int64(n)
			j.mu.Unlock()
		}
	}
	return nil
}

func (j *job) markReceiving(index int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.local.Receiving = nil
	if index >= 0 {
		j.local.Receiving.Set(index)
	}
}

// The worker seals a chunk only after its bytes and proof are durable.
// BitTorrent has already written verified bytes into the same stage.
func (j *job) seal(index int, data, signature []byte, alreadyWritten bool) error {
	h, p := j.rec.Header, j.payload
	n := h.chunkLength(index)
	if n <= 0 || len(data) != n {
		return errors.New("unexpected chunk length")
	}
	hash := sha256.Sum256(data)
	message := proofMessage(h.Generation, index, n, hash[:])
	if len(j.rec.Key) > 0 {
		signature = ed25519.Sign(j.rec.Key, message)
	} else if !ed25519.Verify(h.Key, message, signature) {
		return errBadChunk
	}
	offset := int64(index) * dm.ChunkSize
	var err error
	if alreadyWritten {
		err = p.syncRange(offset, n)
	} else {
		err = p.writeAt(data, offset, true)
	}
	if err != nil {
		return err
	}
	if err = p.writeProof(index, hash[:], signature); err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.local.Verified.Has(index) {
		j.local.Verified.Set(index)
		j.local.Bytes += int64(n)
		if !alreadyWritten {
			j.rate.add(n)
		}
	}
	j.local.Receiving.Clear(index)
	j.rec.State = dm.Running
	j.rec.Error = ""
	return nil
}

var errBadChunk = errors.New("chunk signature mismatch")

func (j *job) finish(ctx context.Context) error {
	j.mu.Lock()
	h, p := j.rec.Header, j.payload
	j.rec.State = dm.Verifying
	j.mu.Unlock()
	if h.Total < 0 || j.local.Bytes != h.Total {
		return errors.New("incomplete verified ranges")
	}
	sum, err := p.digest(ctx, h)
	if err != nil {
		return err
	}
	if len(h.Digest) > 0 && !bytes.Equal(sum, h.Digest) {
		return errors.New("final SHA-256 mismatch")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	j.mu.Lock()

	if len(j.rec.Key) > 0 {
		h.Digest = sum
		data, err := h.encode()
		if err != nil {
			j.mu.Unlock()
			return err
		}
		j.rec.Header = h
		j.rec.Signature = ed25519.Sign(j.rec.Key, data)
	}
	if j.rec.Move != nil {
		j.rec.State = dm.Moving
		err = j.saveLocked()
		j.mu.Unlock()
		if err != nil {
			return err
		}
		return j.publishMove(ctx, p, h)
	}
	defer j.mu.Unlock()
	for i := 0; i < 10000; i++ {
		name := numbered(h.Name, i)
		j.rec.FinalName = name
		if err = j.saveLocked(); err != nil {
			return err
		}
		if _, err = j.host.bind(j.rec.Assigned, false, 0); err != nil {
			return err
		}
		err = j.host.publishAt(h.Origin, j.rec.Assigned, p.base, j.rec.Assigned, name)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		j.payload = j.storage(name)
		j.rec.PublishedID, err = j.payload.stamp()
		if err != nil {
			return folderError(err)
		}
		j.rec.State = dm.Complete
		if err = j.saveLocked(); err != nil {
			return err
		}
		if h.Kind == "Magnet" {
			_ = os.Remove(j.infoPath())
		}
		return nil
	}
	return folderError(errors.New("too many destination name collisions"))
}
