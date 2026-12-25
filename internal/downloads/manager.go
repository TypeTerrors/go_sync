// Package downloads owns local downloads and the private, authenticated
// chunk exchange. The originating device is the only upstream client.
package downloads

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/pathguard"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
)

const maxJobs = 256

type Config struct {
	Destinations, Origins  string // Service-only library declarations and authorized device IDs.
	Signer                 *ecdsa.PrivateKey
	Lifetime               *peerprofile.Lifetime
	LAN                    *autolan.Network
	ResetMode, ResetFolder bool
	Private                bool
	PriorJobs              PriorJobs
	StateDir               string
	Folder                 string
	Reserved               []string
	Device                 dm.Peer
	Port                   int
	Fanout                 int
	NoDHT                  bool
	Budget                 *servers.TransferBudget
	Dial                   []grpc.DialOption
	Addresses              func() []string
	// SessionPeer shares verified, direct endpoints with the folder picker.
	// Each protocol keeps its own identity and receiving policy.
	SessionPeer func(address string, device *pb.SessionDevice)
}

// Registry and endpoint changes use mu. Each job owns its writer, progress
// and cancellation independently, even when two jobs come from the same peer.
type Manager struct {
	verifiers chan struct{}
	probes    chan struct{}
	roster    membership
	cfg       Config
	policyMu  sync.RWMutex
	policy    receiving
	// Per-process revision changes under policyMu on each policy commit.
	// A draft made before a receiver restart can never apply afterwards.
	settingsRevision string
	ctx              context.Context
	cancel           context.CancelFunc
	mu               sync.Mutex
	jobs             map[string]*job
	dormant          map[string]*job // saved incoming work, invisible until an explicit service start
	forgotten        map[string]bool
	reservations     map[string]reservation
	links            map[string]*link
	closed           bool
	network          sync.WaitGroup
	upload           meter
}

func Open(parent context.Context, cfg Config) (*Manager, error) {
	if !validID(cfg.Device.ID) || cfg.Budget == nil {
		return nil, errors.New("invalid download host")
	}
	if err := os.MkdirAll(cfg.StateDir, 0700); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	m := &Manager{verifiers: make(chan struct{}, 2), probes: make(chan struct{}, 4), cfg: cfg, ctx: ctx, cancel: cancel, jobs: map[string]*job{}, dormant: map[string]*job{}, links: map[string]*link{}}
	if err := m.loadRoster(); err != nil {
		cancel()
		return nil, fmt.Errorf("read service membership: %w", err)
	}
	if err := m.loadReservations(); err != nil {
		cancel()
		return nil, fmt.Errorf("read reservations: %w", err)
	}
	if err := m.loadPolicy(); err != nil {
		cancel()
		return nil, fmt.Errorf("read receiving settings: %w", err)
	}
	m.settingsRevision = newSettingsRevision()
	if err := m.loadLibraries(); err != nil {
		cancel()
		return nil, fmt.Errorf("configure service destinations: %w", err)
	}
	b, err := os.ReadFile(filepath.Join(cfg.StateDir, "forgotten.json"))
	if err == nil {
		err = json.Unmarshal(b, &m.forgotten)
	}
	if err != nil && !os.IsNotExist(err) {
		cancel()
		return nil, fmt.Errorf("read forgotten downloads: %w", err)
	}
	if m.forgotten == nil {
		m.forgotten = map[string]bool{}
	}
	for _, entry := range entries {
		id := strings.TrimSuffix(entry.Name(), ".json")
		if entry.Name() != id && validID(id) && !m.forgotten[id] {
			j, err := m.load(id)
			if err != nil {
				cancel()
				return nil, fmt.Errorf("read download %s: %w", id, err)
			}
			// A stopped receiver may have an unfinished copy that another
			// profile has since finished. Preserve the stage for an explicit
			// resume, without restarting a second transfer automatically.
			if cfg.PriorJobs[id] && len(j.rec.Key) == 0 && dm.Active(j.rec.State) && !j.rec.publishedMove() {
				j.rec.State = dm.Paused
				j.rec.Error = "Already handled in another profile. Resume to receive another copy."
			}
			if cfg.Lifetime.Temporary() {
				if len(j.rec.Key) == 0 || j.rec.Header.Origin != cfg.Device.ID {
					m.dormant[id] = j
					continue
				}
				// A new terminal is a fresh sending session. Keep prior
				// downloads available in history without reopening the source.
				j.history = true
				if dm.Active(j.rec.State) {
					j.rec.State = dm.Paused
				}
			}
			m.jobs[id] = j
		}
	}
	for _, j := range m.jobs {
		if !j.history {
			j.start()
		}
	}
	m.network.Go(m.monitorFiles)
	if cfg.Addresses != nil {
		m.network.Go(m.monitorDeliveries)
		m.network.Add(1)
		go m.discover()
	}
	return m, nil
}

// StartService serializes admission and restoring saved receivers with
// the one-way role change. No second process or writer is needed.
func (m *Manager) StartService() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx.Err() != nil {
		return context.Canceled
	}
	if !m.cfg.Lifetime.Temporary() {
		return nil
	}
	if err := m.cfg.Lifetime.Promote(); err != nil {
		return err
	}
	for id, j := range m.dormant {
		m.jobs[id] = j
		j.start()
	}
	m.dormant = nil
	return nil
}

func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	m.cancel()
	m.mu.Unlock()
	m.network.Wait()
	for _, j := range m.list() {
		j.stop()
	}
}

func (m *Manager) list() []*job {
	m.mu.Lock()
	defer m.mu.Unlock()
	jobs := make([]*job, 0, len(m.jobs))
	for _, j := range m.jobs {
		jobs = append(jobs, j)
	}
	return jobs
}

func (m *Manager) lookup(id string) *job {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.jobs[id]
}

func (m *Manager) Snapshot() dm.Snapshot { return m.snapshot("", true) }

// A terminal refresh needs detailed ranges and file lists for just one
// download. Keep the cost of browsing history independent of payload sizes.
func (m *Manager) DownloadView(id string) dm.Snapshot { return m.snapshot(id, false) }

func (m *Manager) snapshot(id string, all bool) dm.Snapshot {
	p := m.current()
	s := dm.Snapshot{Role: m.cfg.Lifetime.Role(), Terminals: m.cfg.Lifetime.Terminals(), Device: m.device(), Folder: p.Inbox.Folder, Peers: m.peers(), Up: m.upload.rate(), Preferences: maps.Clone(p.Preferences)}
	if m.cfg.LAN != nil {
		s.LAN = m.cfg.LAN.Mode()
	}
	s.Device.LastSeen = time.Now()
	jobs := m.list()
	s.Jobs = make([]dm.Job, 0, len(jobs))
	for _, j := range jobs {
		item := j.view(all || j.id == id)
		s.Down += item.Device(s.Device.ID).Rate
		s.Jobs = append(s.Jobs, item)
	}
	sort.Slice(s.Jobs, func(i, k int) bool {
		if s.Jobs[i].Created.Equal(s.Jobs[k].Created) {
			return s.Jobs[i].ID < s.Jobs[k].ID
		}
		return s.Jobs[i].Created.After(s.Jobs[k].Created)
	})
	if !all && id == "" && len(s.Jobs) > 0 {
		index := slices.IndexFunc(s.Jobs, func(j dm.Job) bool {
			return j.State != dm.Complete && j.State != dm.Removed && j.State != dm.Unavailable && j.State != dm.Canceled
		})
		index = max(0, index)
		if j := m.lookup(s.Jobs[index].ID); j != nil {
			s.Jobs[index] = j.snapshot()
		}
	}
	return s
}

func (m *Manager) Action(ctx context.Context, req dm.Request) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if req.Action == "add" {
		return m.add(req, nil)
	}
	j := m.lookup(req.ID)
	if j == nil {
		return "", errors.New("unknown download")
	}
	if req.Action == "resend" {
		return req.ID, j.resend()
	}
	if req.Action == "move" {
		return req.ID, j.move(ctx, req)
	}
	if req.Action == "reroute" {
		return m.replan(j, req)
	}
	if req.Action == "forget" {
		return req.ID, m.forget(j)
	}
	return req.ID, j.action(req)
}

// Forget removes local history and stops serving a finished job. Retain the
// ID so that another holder cannot automatically re-import it on reconnect.
// Published user files are never removed here.
func (m *Manager) forget(j *job) error {
	j.control.Lock()
	defer j.control.Unlock()
	j.mu.Lock()
	terminal := j.rec.State == dm.Canceled || j.rec.State == dm.Complete
	j.mu.Unlock()
	if !terminal {
		return errors.New("cancel the active download before forgetting it")
	}
	j.halt()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.jobs[j.id] != j {
		return errors.New("download unavailable")
	}
	m.forgotten[j.id] = true
	if err := statefile.Write(filepath.Join(m.cfg.StateDir, "forgotten.json"), m.forgotten); err != nil {
		delete(m.forgotten, j.id)
		return err
	}
	delete(m.jobs, j.id)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.rec.State = dm.Canceled
	var errs []error
	for _, p := range []string{j.recordPath(), j.storage("").proofs, j.infoPath()} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Resolve symlinks before checking either direction of overlap, including
// paths with a not-yet-created suffix.
func canonical(name string) (string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	var suffix []string
	for {
		real, err := filepath.EvalSymlinks(abs)
		if err == nil {
			return filepath.Join(append([]string{real}, suffix...)...), nil
		}
		if !os.IsNotExist(err) || filepath.Dir(abs) == abs {
			return "", err
		}
		if _, lerr := os.Lstat(abs); lerr == nil {
			return "", fmt.Errorf("broken symlink in %s", name)
		}
		suffix = append([]string{filepath.Base(abs)}, suffix...)
		abs = filepath.Dir(abs)
	}
}

func (m *Manager) destination(folder string) (string, error) {
	return validateFolder(folder, append([]string{m.cfg.StateDir}, m.cfg.Reserved...)...)
}

// SetupFolder applies the same storage checks as a transfer, without
// creating the folder. Only a new local download inbox may be absent.
func SetupFolder(folder string, mustExist bool, protected ...string) (string, error) {
	path, err := validateFolder(folder, protected...)
	if err != nil {
		return "", err
	}
	dir, err := (location{Folder: path}).open(0)
	if err != nil {
		if !mustExist && errors.Is(err, os.ErrNotExist) && !unavailableMount(path) {
			return path, nil
		}
		return "", err
	}
	return path, dir.Close()
}

func validateFolder(folder string, protected ...string) (string, error) {
	if folder == "" || !filepath.IsAbs(folder) {
		return "", errors.New("choose an absolute download folder")
	}
	folder, err := cleanLocation(folder)
	if err != nil {
		return "", err
	}
	for _, reserved := range protected {
		if reserved == "" {
			continue
		}
		root, err := canonical(reserved)
		if err != nil {
			return "", err
		}
		if overlaps(folder, root) {
			return "", errors.New("choose a download folder separate from sync and private state")
		}
	}
	return folder, nil
}

func overlaps(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	for _, pair := range [][2]string{{a, b}, {b, a}} {
		inside, err := pathguard.Within(pair[0], pair[1])
		if err != nil || inside {
			return true
		}
	}
	return false
}

// A failed preflight has no advertised manifest or stage. A corrected
// submission uses a fresh job key so even a lost acknowledgement to a former
// target cannot cause that target to consume an obsolete binding.
func (m *Manager) replan(j *job, req dm.Request) (string, error) {
	j.control.Lock()
	defer j.control.Unlock()
	j.mu.Lock()
	if j.rec.State != dm.NeedsDestination || len(j.rec.Signature) != 0 || len(j.rec.Key) == 0 {
		j.mu.Unlock()
		return "", errors.New("only an unadvertised submission can be corrected")
	}
	req.Source, req.Folder = j.rec.Source, j.rec.Folder
	req.CheckZIP = j.rec.CheckZIP
	j.mu.Unlock()
	j.halt()
	return m.add(req, j)
}

func (m *Manager) add(req dm.Request, replacing *job) (string, error) {
	// Keep the pin and path from the same policy snapshot. A reservation
	// can block and persist this record before the first call to pinLocked.
	assignment := location{Folder: req.Folder, Label: "Local folder"}
	if req.Folder == "" {
		assignment = m.current().Inbox
	}
	folder, err := m.destination(assignment.Folder)
	if err != nil {
		return "", err
	}
	assignment.Folder = folder
	input := strings.TrimSpace(req.Source)
	if input == "" || len(input) > 32<<10 {
		return "", errors.New("a file, URL, magnet or info hash is required")
	}
	kind := catalog.Kind(input)
	name := "Resolving metadata"
	switch kind {
	case "Magnet":
		input, _ = catalog.Magnet(input)
		name = "Magnet " + catalog.InfoHash(input)[:12] + "…"
		if u, err := url.Parse(input); err == nil && u.Query().Get("dn") != "" {
			name = catalog.Clean(u.Query().Get("dn"))
		}
	case "HTTP", "HTTPS":
		u, err := url.Parse(input)
		if err != nil || u.Host == "" {
			return "", errors.New("invalid download URL")
		}
		name = httpName(u, "")
	default:
		if strings.HasPrefix(input, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			input = filepath.Join(home, input[2:])
		} else if scheme, _, ok := strings.Cut(input, ":"); ok && !filepath.IsAbs(input) {
			switch strings.ToLower(scheme) {
			case "magnet":
				return "", errors.New("invalid magnet, check its info hash")
			case "file":
				u, err := url.Parse(input)
				if err != nil || u.User != nil || u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
					return "", errors.New("choose a local file")
				}
				input = filepath.FromSlash(u.Path)
			default:
				return "", errors.New("use a valid HTTP or HTTPS download URL")
			}
		}
		if !filepath.IsAbs(input) {
			return "", errors.New("use an absolute local file path, valid magnet, hash or URL")
		}
		input, err = filepath.EvalSymlinks(input)
		if err != nil {
			return "", err
		}
		st, err := os.Stat(input)
		if err != nil {
			return "", err
		}
		if !st.Mode().IsRegular() {
			return "", errors.New("select a regular file")
		}
		for _, root := range append([]string{m.cfg.StateDir}, m.cfg.Reserved...) {
			if root == "" {
				continue
			}
			dir, err := canonical(root)
			if err != nil {
				return "", err
			}
			if overlaps(dir, input) {
				return "", errors.New("choose a source outside sync and private state")
			}
		}
		name = filepath.Base(input)
	}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	h := manifest{Key: pub, Origin: m.cfg.Device.ID, Generation: 1, Targets: unique(req.Peers), Name: name, Kind: kind, Total: -1}
	if m.cfg.LAN != nil {
		h.LAN, err = m.cfg.LAN.SignOrigin(pub)
		if err != nil {
			return "", err
		}
	}
	if len(h.Targets) > maxMembers {
		return "", errors.New("too many selected devices")
	}
	for _, id := range h.Targets {
		if !validID(id) || id == h.Origin {
			return "", errors.New("invalid receiver")
		}
	}
	choices := req.Destinations
	if replacing == nil && !req.ReviewedRoutes {
		choices = m.withPreferences(h, choices)
	}
	routes, err := m.validRoutes(h, choices)
	if err != nil {
		return "", err
	}
	rec := record{Shared: m.intendsToShare(h, routes), CatchUp: m.catchUpSet(h), Routes: routes, Assigned: assignment, Header: h, Key: key, Source: input, Folder: folder, State: dm.Queued, Created: time.Now(), Private: m.cfg.Private}
	rec.CheckZIP = kind == "Magnet" && req.CheckZIP
	j := m.newJob(rec)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return "", context.Canceled
	}
	for _, other := range m.jobs {
		if other == replacing {
			continue
		}
		other.mu.Lock()
		same := other.rec.Source == input
		if kind == "Magnet" && other.rec.Header.Kind == "Magnet" && other.rec.Source != "" {
			same = catalog.InfoHash(input) == catalog.InfoHash(other.rec.Source)
		}
		duplicate := same && other.rec.State != dm.Canceled && other.rec.State != dm.Complete
		if duplicate && (m.cfg.Private != other.rec.Private || !m.sameNetwork(other.rec.Header)) {
			other.mu.Unlock()
			return other.id, dm.ExistingJob{ID: other.id}
		}
		conflict := duplicate && (!slices.Equal(unique(other.rec.Header.Targets), h.Targets) || !sameRoutes(routes, other.rec.Routes) || req.Folder != "" && folder != other.rec.Folder)
		other.mu.Unlock()
		if conflict {
			return other.id, dm.ExistingJob{ID: other.id}
		}
		if duplicate {
			return other.id, nil
		}
	}
	if len(m.jobs)+len(m.dormant) >= maxJobs {
		return "", errors.New("download history full, remove old jobs first")
	}
	if replacing != nil {
		replacing.mu.Lock()
		defer replacing.mu.Unlock()
		if replacing.rec.State != dm.NeedsDestination || m.jobs[replacing.id] != replacing {
			return "", errors.New("submission changed")
		}
		j.rec.Assigned = replacing.rec.Assigned
		j.rec.Folder = replacing.rec.Folder
	}
	if err := statefile.Write(j.recordPath(), j.rec); err != nil {
		return "", err
	}
	if replacing != nil {
		replacing.rec.State = dm.Canceled
		replacing.rec.Error = "Replaced by corrected submission"
		if err := replacing.saveLocked(); err != nil {
			replacing.rec.State = dm.NeedsDestination
			replacing.rec.Error = err.Error()
			return "", errors.Join(err, os.Remove(j.recordPath()))
		}
	}
	m.jobs[j.id] = j
	j.start()
	return j.id, nil
}

// A rolling sample avoids presenting the previous rate forever after a stall.
type meter struct {
	mu      sync.Mutex
	samples [8]sample
}

type sample struct{ tick, bytes int64 }

func (m *meter) add(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tick := time.Now().UnixMilli() / 250
	entry := &m.samples[tick%8]
	if entry.tick != tick {
		*entry = sample{tick: tick}
	}
	entry.bytes += int64(n)
}

func (m *meter) rate() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UnixMilli() / 250
	var sum int64
	for _, s := range m.samples {
		if now-s.tick < 8 {
			sum += s.bytes
		}
	}
	return sum / 2
}
