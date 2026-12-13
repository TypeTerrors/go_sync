package downloads

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// A move is journalled in the job record. The assigned folder and payload
// remain the serving location until the new name is verified and durable.
// Candidate and Token are persisted together before the exclusive rename.
type moveIntent struct {
	Target          location
	Published       bool   // source is a user-visible finished copy
	Stage           string // private stage for a second filesystem
	Candidate       string
	SourceID, Token diskID
}

type previousCopy struct {
	From  location
	Name  string
	Token diskID
}

func newMove(to location, published bool) *moveIntent {
	return &moveIntent{Target: to, Published: published, Stage: ".gosync-local-move-" + rand.Text()}
}

func (r record) publishedMove() bool { return r.Move != nil && r.Move.Published }

func (r record) destination() location {
	if r.Move != nil {
		return r.Move.Target
	}
	return r.Assigned
}

func checkMove(r record) error {
	name := func(s string) bool { return s != "." && filepath.IsLocal(s) && filepath.Base(s) == s }
	pinned := func(l location) bool { return filepath.IsAbs(l.Folder) && l.Volume != (diskID{}) }
	if m := r.Move; m != nil {
		if !pinned(m.Target) || !strings.HasPrefix(m.Stage, ".gosync-local-move-") || !name(m.Stage) ||
			m.Published && (r.FinalName == "" || len(r.Header.Digest) == 0) ||
			m.Candidate != "" && (!name(m.Candidate) || m.Token == (diskID{}) || m.SourceID == (diskID{})) {
			return errors.New("invalid saved move")
		}
	}
	if p := r.Previous; p != nil && (!pinned(p.From) || !name(p.Name) || p.Token == (diskID{}) || r.State != dm.Complete || p.From.Volume == r.Assigned.Volume) {
		return errors.New("invalid previous location")
	}
	return nil
}

func (p *payload) stamp() (diskID, error) {
	root, err := p.root(false)
	if err != nil {
		return diskID{}, err
	}
	defer root.Close()
	info, err := root.Lstat(p.base)
	if err != nil {
		return diskID{}, err
	}
	return identityOfEntry(info)
}

func (p *payload) at(loc location, name string) *payload {
	dst := newPayload(loc.Folder, name, p.proofs, p.files)
	dst.volume = loc.Volume
	return dst
}

// Fsync directory entries as well as file contents before publication. A
// zero-length file can have no chunks, so it also needs an explicit sync.
func (p *payload) syncTree() error {
	root, err := p.root(true)
	if err != nil {
		return err
	}
	defer root.Close()
	dirs := map[string]bool{".": true}
	for i := 0; i < max(1, len(p.files)); i++ {
		name := p.name(i)
		if f, err := openPartial(root, name); err != nil {
			return err
		} else {
			err = f.Sync()
			if e := f.Close(); e != nil && err == nil {
				err = e
			}
			if err != nil {
				return err
			}
		}
		for dir := filepath.Dir(name); !dirs[dir]; dir = filepath.Dir(dir) {
			dirs[dir] = true
		}
	}
	for dir := range dirs {
		f, err := root.Open(dir)
		if err != nil {
			return err
		}
		err = f.Sync()
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// A crash may leave complete or partial chunks at the second stage. Resume
// by validating them against the same origin-signed proof table.
func copyVerified(ctx context.Context, src, dst *payload, h manifest) error {
	if err := dst.prepare(); err != nil {
		return folderError(err)
	}
	buf := make([]byte, dm.ChunkSize)
	for i := 0; h.chunkLength(i) > 0; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		data := buf[:h.chunkLength(i)]
		if _, err := dst.checked(h, i, data); err == nil {
			continue
		}
		if _, err := src.checked(h, i, data); err != nil {
			return fmt.Errorf("source chunk %d changed: %w", i, err)
		}
		if err := dst.writeAt(data, int64(i)*dm.ChunkSize, true); err != nil {
			return folderError(err)
		}
	}
	if err := dst.syncTree(); err != nil {
		return folderError(err)
	}
	sum, err := dst.digest(ctx, h)
	if err != nil {
		return folderError(err)
	}
	if !bytes.Equal(sum, h.Digest) {
		return folderError(errors.New("copied file failed verification"))
	}
	return nil
}

func numbered(name string, i int) string {
	if i == 0 {
		return name
	}
	ext := filepath.Ext(name)
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext)
}

// publishMove runs on the sole job worker. No job lock spans a full copy,
// rehash or disk flush, so relays can read from the original in the meantime.
func (j *job) publishMove(ctx context.Context, p *payload, h manifest) error {
	j.mu.Lock()
	mv, from := *j.rec.Move, j.rec.Assigned
	j.mu.Unlock()
	srcID, err := p.stamp()
	if err != nil {
		return folderError(err)
	}
	mv.SourceID, mv.Token = srcID, srcID
	if !j.host.current().allowsPublication(h.Origin, mv.Target) {
		return errPublicationDenied
	}
	if _, err = j.host.bind(mv.Target, false, 0); err != nil {
		return err
	}
	if from.Volume.Device == mv.Target.Volume.Device {
		// Linux can return EXDEV between two bind mounts even when both
		// report the same device. Fall back to the verified copy journal.
		err = j.publishCandidate(ctx, p, h, mv, from, p.base)
		if !errors.Is(err, syscall.EXDEV) {
			return err
		}
	}
	stage := p.at(mv.Target, mv.Stage)
	if _, err := stage.stamp(); errors.Is(err, os.ErrNotExist) {
		if _, err = j.host.bind(mv.Target, false, h.Total); err != nil {
			return err
		}
	}
	if err = copyVerified(ctx, p, stage, h); err != nil {
		return err
	}
	mv.Token, err = stage.stamp()
	if err != nil {
		return folderError(err)
	}
	return j.publishCandidate(ctx, p, h, mv, mv.Target, mv.Stage)
}

func (j *job) publishCandidate(ctx context.Context, p *payload, h manifest, mv moveIntent, from location, base string) error {
	var err error
	for i := 0; i < 10000; i++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		move := mv
		move.Candidate = numbered(h.Name, i)
		j.mu.Lock()
		j.rec.Move = &move
		err = j.saveLocked()
		j.mu.Unlock()
		if err != nil {
			return err
		}
		if _, err = j.host.bind(move.Target, false, 0); err != nil {
			return err
		}
		if id, err := p.at(from, base).stamp(); err != nil || id != move.Token {
			return folderError(errors.New("file changed before publication"))
		}
		err = j.host.publishAt(h.Origin, from, base, move.Target, move.Candidate)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		return j.adopt(ctx, move)
	}
	return folderError(errors.New("too many destination name collisions"))
}

// A crash after rename and before updating the serving path is different
// from a name collision. Both the exact inode and verified bytes must match.
func (j *job) recoverMove(ctx context.Context) (bool, error) {
	j.mu.Lock()
	r := j.rec
	p := j.storage(r.FinalName)
	j.mu.Unlock()
	if r.State == dm.Complete && r.Previous != nil {
		j.removePrevious(ctx)
		return true, nil
	}
	if r.Move == nil || r.Move.Candidate == "" {
		return false, nil
	}
	mv := *r.Move
	candidate := p.at(mv.Target, mv.Candidate)
	id, err := candidate.stamp()
	if err == nil && id == mv.Token {
		sum, err := candidate.digest(ctx, r.Header)
		if err != nil {
			return true, folderError(err)
		}
		if !bytes.Equal(sum, r.Header.Digest) {
			return true, folderError(errors.New("moved file changed after publication"))
		}
		dir, err := mv.Target.open(0)
		if err != nil {
			return true, err
		}
		err = dir.Sync()
		dir.Close()
		if err != nil {
			return true, folderError(err)
		}
		return true, j.adopt(ctx, mv)
	}
	// A collision can be retried from the intact source. Do not create
	// a replacement stage if the move was interrupted after a rename.
	actual, err := p.stamp()
	if err != nil || actual != mv.SourceID {
		return true, folderError(errors.New("restore the original or destination volume before retrying"))
	}
	return false, nil
}

func (j *job) adopt(ctx context.Context, mv moveIntent) error {
	j.mu.Lock()
	old := j.rec
	before := old.Stage
	if mv.Published {
		before = old.FinalName
	}
	p := j.storage(before).at(mv.Target, mv.Candidate)
	if id, err := p.stamp(); err != nil || id != mv.Token {
		j.mu.Unlock()
		return folderError(errors.New("moved copy was replaced"))
	}
	// An exclusive rename retains the source identity. A verified copy
	// gets a new one, even across bind mounts on the same filesystem.
	if mv.SourceID != mv.Token {
		j.rec.Previous = &previousCopy{From: old.Assigned, Name: before, Token: mv.SourceID}
	}
	j.rec.Assigned, j.rec.Folder = mv.Target, mv.Target.Folder
	j.rec.FinalName, j.rec.Move = mv.Candidate, nil
	j.rec.PublishedID = mv.Token
	j.issue = ""
	j.rec.State, j.rec.Error = dm.Complete, ""
	if err := j.saveLocked(); err != nil {
		j.rec = old
		j.mu.Unlock()
		return err
	}
	j.payload = p
	j.local.Bytes = old.Header.Total
	for i := 0; old.Header.chunkLength(i) > 0; i++ {
		j.local.Verified.Set(i)
	}
	j.mu.Unlock()
	if old.Header.Kind == "Magnet" {
		_ = os.Remove(j.infoPath())
	}
	j.removePrevious(ctx)
	return nil
}

func (j *job) removePrevious(ctx context.Context) {
	j.mu.Lock()
	old, h, p, published := j.rec.Previous, j.rec.Header, j.payload, j.rec.PublishedID
	j.mu.Unlock()
	if old == nil {
		return
	}
	before := p.at(old.From, old.Name)
	sum, err := p.digest(ctx, h)
	if err == nil && !bytes.Equal(sum, h.Digest) {
		err = errors.New("published copy changed before cleanup")
	}
	if err == nil && published != (diskID{}) {
		if actual, e := p.stamp(); e != nil || actual != published {
			err = errors.New("published copy replaced before cleanup")
		}
	}
	if err == nil {
		err = before.removeVerified(ctx, old.Token, h)
	}
	if ctx.Err() != nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if err != nil {
		j.rec.Error = "New copy ready · original retained for review"
	}
	// Once an original is left for manual review, never delete it
	// automatically on a later restart, even if its bytes match again.
	j.rec.Previous = nil
	_ = j.saveLocked()
}

// Never recursively delete a published folder. A newly added file, link,
// replacement inode or changed digest leaves the old content alone.
func (p *payload) removeVerified(ctx context.Context, token diskID, h manifest) error {
	id, err := p.stamp()
	if err != nil {
		return err
	}
	if id != token {
		return errors.New("original was replaced")
	}
	sum, err := p.digest(ctx, h)
	if err != nil {
		return err
	}
	if !bytes.Equal(sum, h.Digest) {
		return errors.New("original was edited")
	}
	root, err := p.root(true)
	if err != nil {
		return err
	}
	defer root.Close()
	if id, err := p.stamp(); err != nil || id != token {
		return errors.New("original changed during cleanup")
	}
	if len(p.files) > 0 {
		tree, err := stageTree(root, p.base)
		if err != nil {
			return err
		}
		defer tree.Close()
		dirs := map[string]bool{}
		for _, f := range p.files {
			path := filepath.FromSlash(f.Name)
			if err := tree.Remove(path); err != nil {
				return err
			}
			for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
				dirs[parent] = true
			}
		}
		paths := make([]string, 0, len(dirs))
		for d := range dirs {
			paths = append(paths, d)
		}
		slices.Sort(paths)
		for i := len(paths) - 1; i >= 0; i-- {
			if err := tree.Remove(paths[i]); err != nil {
				return err
			}
		}
	}
	if err = root.Remove(p.base); err != nil {
		return err
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
