package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
)

const maxActive = 8
const maxRecords = 1024

type savedRecord struct {
	Session       Session           `json:"session"`
	Capabilities  map[string]string `json:"capabilities,omitempty"`
	Capability    string            `json:"capability,omitempty"`
	FinalManifest *pb.FileList      `json:"final_manifest,omitempty"`
	Origin        string            `json:"source_origin,omitempty"`
	Automatic     bool              `json:"automatic,omitempty"`
	ReceiveRoot   string            `json:"receive_root,omitempty"`
}
type record struct {
	command          sync.Mutex // serializes local lifecycle requests across worker cancellation
	op               sync.Mutex
	engineMu         sync.RWMutex
	engine           *servers.Engine
	engineGeneration string      // protected by engineMu, paired with engine counters
	saved            savedRecord // protected by Manager.mu
	ctx              context.Context
	cancel           context.CancelFunc
	done             chan struct{}
	running          bool // protected by Manager.mu
}
type Manager struct {
	cfg          Config
	ctx          context.Context
	cancel       context.CancelFunc
	mu           sync.Mutex
	device       Peer
	peers        map[string]Peer
	jobs         map[string]*record
	closed       bool
	receiveRoot  string
	receiveError string
	scanSlots    chan struct{}
}

func New(ctx context.Context, cfg Config) (*Manager, error) {
	if cfg.StateDir == "" || cfg.Port < 1 || cfg.Port > 65535 {
		return nil, fmt.Errorf("session manager needs a private state path and listening port")
	}
	if cfg.Interval <= 0 {
		cfg.Interval = time.Second
	}
	if cfg.Transfers == 0 {
		cfg.Transfers = 2
	}
	if cfg.BlockSize == 0 {
		cfg.BlockSize = 64 * 1024
	}
	if cfg.BlockSize < 1024 || cfg.BlockSize > 1<<20 {
		return nil, fmt.Errorf("invalid session block size")
	}
	if cfg.ReceiveMode == "" {
		cfg.ReceiveMode = "manual"
	}
	if cfg.ReceiveMode != "automatic" && cfg.ReceiveMode != "manual" && cfg.ReceiveMode != "off" {
		return nil, fmt.Errorf("receive mode must be automatic, manual, or off")
	}
	if cfg.ReceiveFolder != "" {
		cfg.ReceiveFolder, _ = filepath.Abs(cfg.ReceiveFolder)
	}
	var err error
	cfg.StateDir, err = filepath.Abs(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(cfg.StateDir, 0700); err != nil {
		return nil, err
	}
	if err = os.Chmod(cfg.StateDir, 0700); err != nil {
		return nil, err
	}
	cfg.StateDir, err = filepath.EvalSymlinks(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	if cfg.Budget == nil {
		cfg.Budget, err = servers.NewTransferBudget(cfg.Transfers, cfg.UploadLimit, cfg.TransferQuantum)
		if err != nil {
			return nil, err
		}
	}
	for i, root := range cfg.ReservedRoots {
		cfg.ReservedRoots[i], err = canonicalDirectory(root, false)
		if err != nil {
			return nil, fmt.Errorf("reserved folder: %w", err)
		}
	}
	if cfg.Name == "" {
		cfg.Name, _ = os.Hostname()
	}
	if !validLabel(cfg.Name) {
		return nil, fmt.Errorf("invalid device name")
	}
	ctx, cancel := context.WithCancel(ctx)
	m := &Manager{cfg: cfg, ctx: ctx, cancel: cancel, peers: map[string]Peer{}, jobs: map[string]*record{}, scanSlots: make(chan struct{}, 2)}
	identityFile := filepath.Join(cfg.StateDir, "device.json")
	raw, err := os.ReadFile(identityFile)
	if errors.Is(err, os.ErrNotExist) {
		m.device.ID, err = randomHex(16)
		if err == nil {
			err = statefile.Write(identityFile, Peer{ID: m.device.ID})
		}
	} else if err == nil {
		err = json.Unmarshal(raw, &m.device)
	}
	if err != nil || !validHex(m.device.ID, 16) {
		cancel()
		return nil, fmt.Errorf("load session device identity: %v", err)
	}
	m.device.Name = cfg.Name
	m.device.Compatible = true
	m.device.LastSeen = time.Now()
	entries, err := os.ReadDir(filepath.Join(cfg.StateDir, "records"))
	if err != nil && !os.IsNotExist(err) {
		cancel()
		return nil, err
	}
	for _, item := range entries {
		if item.IsDir() || !strings.HasSuffix(item.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(cfg.StateDir, "records", item.Name()))
		if err != nil {
			cancel()
			return nil, err
		}
		var saved savedRecord
		if err = json.Unmarshal(raw, &saved); err != nil {
			cancel()
			return nil, fmt.Errorf("corrupt session record %s: %w", item.Name(), err)
		}
		if !validHex(saved.Session.ID, 16) || item.Name() != saved.Session.ID+".json" || (saved.Session.Role != "send" && saved.Session.Role != "receive") {
			cancel()
			return nil, fmt.Errorf("invalid session record %s", item.Name())
		}
		m.jobs[saved.Session.ID] = &record{saved: saved}
	}
	if len(m.jobs) > maxRecords {
		cancel()
		return nil, fmt.Errorf("session history exceeds configured safety limit")
	}
	m.mu.Lock()
	// Reopen active jobs only; a canceled or finished session never restarts itself.
	for _, r := range m.jobs {
		if !m.suspendedLocked(r) {
			m.restartLocked(r)
		}
	}
	m.mu.Unlock()
	return m, nil
}
func (m *Manager) suspendedLocked(r *record) bool {
	return m.cfg.SuspendReceivers && r.saved.Session.Role == "receive"
}

func (m *Manager) restartLocked(r *record) {
	if r.saved.Session.Folder != "" && !terminal(r.saved.Session.State) {
		if err := m.startLocked(r); err != nil {
			r.saved.Session.State = "attention"
			r.saved.Session.Error = err.Error()
			_ = m.persistLocked(r)
		}
	}
}

// StartReceivers restores incoming transfer sessions only on an explicit
// service launch. The saved folder and approval policy are unchanged.
func (m *Manager) StartReceivers() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || !m.cfg.SuspendReceivers {
		return
	}
	m.cfg.SuspendReceivers = false
	for _, r := range m.jobs {
		if r.saved.Session.Role == "receive" {
			m.restartLocked(r)
		}
	}
}

func validLabel(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= 256 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}
func terminal(state string) bool { return state == "complete" || state == "canceled" }
func (m *Manager) Register(reg grpc.ServiceRegistrar) {
	pb.RegisterTransferSessionServiceServer(reg, &peerService{manager: m})
}
func (m *Manager) persistLocked(r *record) error {
	err := statefile.Write(filepath.Join(m.cfg.StateDir, "records", r.saved.Session.ID+".json"), r.saved)
	if err != nil {
		r.saved.Session.State = "attention"
		r.saved.Session.Error = "cannot persist session state: " + err.Error()
	}
	return err
}
func (m *Manager) copySessionLocked(r *record) Session {
	s := r.saved.Session
	s.Participants = append([]Participant{}, s.Participants...)
	return s
}

// PeerAddresses returns direct endpoints without polling each job's metrics.
func (m *Manager) PeerAddresses() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.peers))
	for _, p := range m.peers {
		out = append(out, p.Address)
	}
	return out
}
func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	receiving, publicError := m.receivingLocked()
	device := m.device
	device.ReceiveMode, device.ReceiveFolder, device.ReceiveError = receiving.Mode, m.receiveLabel(), publicError
	out := Snapshot{Protocol: Protocol, PID: os.Getpid(), Device: device, Receiving: &receiving, Updated: time.Now(), Insecure: m.cfg.Insecure, Peers: []Peer{}, Sessions: []Session{}}
	records := make([]*record, 0, len(m.jobs))
	for _, p := range m.peers {
		out.Peers = append(out.Peers, p)
	}
	for _, r := range m.jobs {
		if m.suspendedLocked(r) {
			continue
		}
		out.Sessions = append(out.Sessions, m.copySessionLocked(r))
		records = append(records, r)
	}
	m.mu.Unlock()
	for i, r := range records {
		// Read the generation together with its engine counters. Do not hold
		// the manager mutex while waiting for engine shutdown or data handlers.
		r.engineMu.RLock()
		if r.engine != nil {
			out.Sessions[i].Metrics = r.engine.Metrics()
			out.Sessions[i].MetricsGeneration = r.engineGeneration
		}
		r.engineMu.RUnlock()
	}
	sort.Slice(out.Peers, func(i, j int) bool { return out.Peers[i].Name < out.Peers[j].Name })
	sort.Slice(out.Sessions, func(i, j int) bool { return out.Sessions[i].Created.After(out.Sessions[j].Created) })
	return out
}

func (m *Manager) job(id string) (*record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.jobs[id]
	if r == nil || m.suspendedLocked(r) {
		return nil, fmt.Errorf("unknown transfer session")
	}
	if m.closed {
		return nil, fmt.Errorf("GoSync is stopping")
	}
	return r, nil
}
func (m *Manager) checkRootLocked(root, id string) error {
	if overlaps(root, m.cfg.StateDir) {
		return fmt.Errorf("folder overlaps private session state")
	}
	for _, reserved := range m.cfg.ReservedRoots {
		if overlaps(root, reserved) {
			return fmt.Errorf("folder is owned by permanent synchronization; choose a separate session folder")
		}
	}
	for key, r := range m.jobs {
		if key != id && r.saved.Session.Folder != "" && !terminal(r.saved.Session.State) && overlaps(root, r.saved.Session.Folder) {
			return fmt.Errorf("folder overlaps transfer session %s", key)
		}
	}
	return nil
}
func (m *Manager) startLocked(r *record) error {
	if m.closed || m.ctx.Err() != nil {
		return fmt.Errorf("GoSync is stopping")
	}
	if r.running {
		return nil
	}
	count := 0
	for _, other := range m.jobs {
		if other.running {
			count++
		}
	}
	if count >= maxActive {
		return fmt.Errorf("at most %d transfer sessions may run at once", maxActive)
	}
	s := r.saved.Session
	if s.Role == "receive" && r.saved.Automatic {
		if err := m.prepareAutomaticDestinationLocked(r); err != nil {
			return err
		}
	}
	root, err := canonicalDirectory(s.Folder, false)
	if err != nil {
		return err
	}
	if root != s.Folder {
		return fmt.Errorf("session folder identity changed")
	}
	if err = m.checkRootLocked(root, s.ID); err != nil {
		return err
	}
	if s.Role == "send" {
		if err = m.checkSourceInboxLocked(root); err != nil {
			return err
		}
	}
	options := []servers.Option{servers.WithFolderID(s.ID), servers.WithTransferBudget(m.cfg.Budget), servers.WithStoredState()}
	if s.Role == "receive" {
		options = append(options, servers.WithReplicaOnly())
	} else if r.saved.Origin == "" {
		options = append(options, servers.WithBootstrap("seed"))
	}
	engine, err := servers.NewEngine(root, filepath.Join(m.cfg.StateDir, "engines", s.ID), options...)
	if err != nil {
		return err
	}
	engine.BlockSize = m.cfg.BlockSize
	if r.saved.Origin != "" && r.saved.Origin != engine.ID() {
		engine.Close()
		return fmt.Errorf("session history identity changed; refusing to replace existing revision history")
	}
	generation, err := randomHex(16)
	if err != nil {
		engine.Close()
		return err
	}
	r.saved.Origin = engine.ID()
	r.saved.Session.MetricsGeneration = generation
	r.saved.Session.Metrics = engine.Metrics()
	if err = m.persistLocked(r); err != nil {
		engine.Close()
		return err
	}
	r.engineMu.Lock()
	r.engine = engine
	r.engineGeneration = generation
	r.engineMu.Unlock()
	r.ctx, r.cancel = context.WithCancel(m.ctx)
	r.done = make(chan struct{})
	r.running = true
	if s.Role == "receive" && r.saved.Automatic {
		m.receiveError = ""
	}
	go m.run(r)
	return nil
}
func (m *Manager) Create(ctx context.Context, request CreateRequest) (Session, error) {
	root, err := canonicalSelection(request.Folder)
	if err != nil {
		return Session{}, err
	}
	if request.Label == "" {
		request.Label = filepath.Base(root)
	}
	if !validLabel(request.Label) {
		return Session{}, fmt.Errorf("choose a session label of 1–256 printable bytes")
	}
	if len(request.Peers) == 0 || len(request.Peers) > 32 {
		return Session{}, fmt.Errorf("choose between 1 and 32 receiving devices")
	}
	// Discovery is a hint, not a promise of current receiving readiness. Read
	// each selected endpoint again before creating a source job or directory.
	for _, id := range request.Peers {
		m.mu.Lock()
		p, known := m.peers[id]
		m.mu.Unlock()
		if !known {
			return Session{}, fmt.Errorf("receiving device %s is not discovered; refresh devices first", id)
		}
		current, err := m.addPeer(ctx, p.Address, id)
		if err != nil {
			return Session{}, fmt.Errorf("refresh receiving device %s: %w", p.Name, err)
		}
		if current.ReceiveMode == "off" {
			return Session{}, fmt.Errorf("%s has disabled incoming transfers", current.Name)
		}
		if current.ReceiveError != "" {
			return Session{}, fmt.Errorf("%s cannot receive: %s", current.Name, current.ReceiveError)
		}
	}
	id, err := randomHex(16)
	if err != nil {
		return Session{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Session{}, fmt.Errorf("GoSync is stopping")
	}
	if len(m.jobs) >= maxRecords {
		return Session{}, fmt.Errorf("session history limit reached")
	}
	if err = m.checkRootLocked(root, id); err != nil {
		return Session{}, err
	}
	if err = m.checkSourceInboxLocked(root); err != nil {
		return Session{}, err
	}
	now := time.Now()
	r := &record{saved: savedRecord{Session: Session{ID: id, Label: request.Label, Role: "send", Folder: root, State: "watching", Source: m.device, Created: now, Updated: now, Participants: []Participant{}}, Capabilities: map[string]string{}}}
	for _, selector := range request.Peers {
		p, ok := m.peers[selector]
		if !ok {
			return Session{}, fmt.Errorf("receiving device %s is not discovered; refresh devices first", selector)
		}
		if _, duplicate := r.saved.Capabilities[p.ID]; duplicate {
			return Session{}, fmt.Errorf("duplicate receiving device")
		}
		token, err := randomHex(32)
		if err != nil {
			return Session{}, err
		}
		r.saved.Capabilities[p.ID] = token
		r.saved.Session.Participants = append(r.saved.Session.Participants, Participant{Peer: p, State: "offered"})
	}
	if err = os.MkdirAll(root, 0755); err != nil {
		return Session{}, err
	}
	m.jobs[id] = r
	if err = m.persistLocked(r); err != nil {
		delete(m.jobs, id)
		return Session{}, err
	}
	if err = m.startLocked(r); err != nil {
		r.saved.Session.State = "attention"
		r.saved.Session.Error = err.Error()
		_ = m.persistLocked(r)
		return Session{}, err
	}
	return m.copySessionLocked(r), nil
}
func (m *Manager) Accept(ctx context.Context, id, folder string) (Session, error) {
	root, err := canonicalSelection(folder)
	if err != nil {
		return Session{}, err
	}
	r, err := m.job(id)
	if err != nil {
		return Session{}, err
	}
	r.command.Lock()
	defer r.command.Unlock()
	r.op.Lock()
	defer r.op.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Session{}, fmt.Errorf("GoSync is stopping")
	}
	if r.saved.Session.Role != "receive" {
		return Session{}, fmt.Errorf("only an incoming offer can be accepted")
	}
	if r.saved.Session.Folder != "" {
		if r.saved.Session.Folder == root {
			return m.copySessionLocked(r), nil
		}
		return Session{}, fmt.Errorf("this session already owns a destination")
	}
	if r.saved.Session.State != "offered" {
		return Session{}, fmt.Errorf("offer is not awaiting acceptance")
	}
	if err = m.checkRootLocked(root, id); err != nil {
		return Session{}, err
	}
	if err = os.MkdirAll(root, 0755); err != nil {
		return Session{}, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return Session{}, err
	}
	if len(entries) != 0 {
		return Session{}, fmt.Errorf("choose an empty destination folder; existing files are never overwritten by accepting an offer")
	}
	r.saved.Session.Folder = root
	r.saved.Session.State = "watching"
	r.saved.Session.Updated = time.Now()
	if err = m.persistLocked(r); err != nil {
		return Session{}, err
	}
	if err = m.startLocked(r); err != nil {
		r.saved.Session.State = "attention"
		r.saved.Session.Error = err.Error()
		_ = m.persistLocked(r)
		return Session{}, err
	}
	return m.copySessionLocked(r), nil
}
func (m *Manager) Finish(ctx context.Context, id string) error {
	r, err := m.job(id)
	if err != nil {
		return err
	}
	r.command.Lock()
	defer r.command.Unlock()
	r.op.Lock()
	defer r.op.Unlock()
	m.mu.Lock()
	s := r.saved.Session
	running := r.running
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return fmt.Errorf("GoSync is stopping")
	}
	if s.Role != "send" {
		return fmt.Errorf("finish must be requested on the sending computer")
	}
	if s.State == "complete" {
		return nil
	}
	if !running {
		return fmt.Errorf("resume the session before finishing")
	}
	r.engineMu.RLock()
	defer r.engineMu.RUnlock()
	if r.engine == nil {
		return fmt.Errorf("session is stopping")
	}
	list, err := strictManifest(r.engine)
	if err != nil {
		return err
	}
	digest, count, size, err := manifestDigest(list)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.saved.Session.State == "finalizing" && r.saved.Session.FinalDigest == digest {
		return nil
	}
	r.saved.FinalManifest = list
	r.saved.Session.FinalDigest = digest
	r.saved.Session.FinishEpoch++
	r.saved.Session.State = "finalizing"
	r.saved.Session.Error = ""
	r.saved.Session.Files = count
	r.saved.Session.Bytes = size
	r.saved.Session.Updated = time.Now()
	for i := range r.saved.Session.Participants {
		r.saved.Session.Participants[i].Receipt = ""
		if r.saved.Session.Participants[i].Destination != "" {
			r.saved.Session.Participants[i].State = "accepted"
		}
	}
	return m.persistLocked(r)
}
func strictManifest(e *servers.Engine) (*pb.FileList, error) {
	if err := e.Rescan(); err != nil {
		return nil, err
	}
	issues, err := e.Verify()
	if err != nil {
		return nil, err
	}
	if len(issues) > 0 {
		return nil, fmt.Errorf("folder is changing or contains unsupported entries: %s: %s", issues[0].Path, issues[0].Problem)
	}
	return e.Manifest()
}
func (m *Manager) Cancel(ctx context.Context, id string) error {
	r, err := m.job(id)
	if err != nil {
		return err
	}
	r.command.Lock()
	defer r.command.Unlock()
	m.mu.Lock()
	if r.saved.Session.State == "complete" {
		m.mu.Unlock()
		return fmt.Errorf("a completed session cannot be canceled")
	}
	cancel := r.cancel
	done := r.done
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	r.op.Lock()
	defer r.op.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return fmt.Errorf("GoSync is stopping")
	}
	if r.saved.Session.State == "complete" {
		return fmt.Errorf("session completed while cancellation was requested")
	}
	r.saved.Session.State = "canceled"
	r.saved.Session.Error = ""
	r.saved.Session.Updated = time.Now()
	return m.persistLocked(r)
}
func (m *Manager) Resume(ctx context.Context, id string) error {
	r, err := m.job(id)
	if err != nil {
		return err
	}
	r.command.Lock()
	defer r.command.Unlock()
	r.op.Lock()
	defer r.op.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return fmt.Errorf("GoSync is stopping")
	}
	if r.running && r.saved.Session.State == "watching" {
		return nil
	}
	if r.running && (r.saved.Session.State == "finalizing" || r.saved.Session.State == "verifying") {
		return fmt.Errorf("session is already verifying its final manifest")
	}
	if r.saved.Session.State == "complete" {
		return fmt.Errorf("session is complete; create a new session for more downloads")
	}
	if r.saved.Session.Folder == "" {
		if r.saved.Session.Role == "receive" && r.saved.Session.State == "canceled" {
			// Undo declining an offer. The next offer follows the current local
			// receiving policy; manual mode still requires a chosen destination.
			r.saved.Session.State = "offered"
			r.saved.Session.Error = ""
			r.saved.Session.Updated = time.Now()
			return m.persistLocked(r)
		}
		return fmt.Errorf("accept the incoming offer before resuming")
	}
	r.saved.Session.State = "watching"
	r.saved.Session.Error = ""
	if r.saved.Session.Role == "send" {
		r.saved.Session.FinalDigest = ""
		for i := range r.saved.Session.Participants {
			r.saved.Session.Participants[i].Receipt = ""
			if r.saved.Session.Participants[i].Destination != "" {
				r.saved.Session.Participants[i].State = "accepted"
			}
		}
		r.saved.FinalManifest = nil
		r.saved.Session.FinishEpoch++
	}
	// A receiver's verified receipt remains useful after local cancellation:
	// the source may have completed while this receiver was stopped. Poll
	// compares the epoch, and completion still verifies local contents again.
	r.saved.Session.Updated = time.Now()
	if err = m.persistLocked(r); err != nil {
		return err
	}
	if err = m.startLocked(r); err != nil {
		r.saved.Session.State = "attention"
		r.saved.Session.Error = err.Error()
		_ = m.persistLocked(r)
		return err
	}
	return nil
}
func (m *Manager) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	m.cancel()
	var waits []chan struct{}
	for _, r := range m.jobs {
		if r.running {
			waits = append(waits, r.done)
		}
	}
	m.mu.Unlock()
	for _, done := range waits {
		<-done
	}
	return nil
}
func (m *Manager) AddPeer(ctx context.Context, address string) (Peer, error) {
	return m.addPeer(ctx, address, "")
}
func (m *Manager) addPeer(ctx context.Context, address, expectedID string) (Peer, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return Peer{}, fmt.Errorf("use a device host:port")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := grpc.NewClient(address, m.cfg.DialOptions...)
	if err != nil {
		return Peer{}, err
	}
	defer conn.Close()
	info, err := pb.NewTransferSessionServiceClient(conn).Device(ctx, &pb.Empty{})
	if err != nil {
		return Peer{}, err
	}
	return m.recordPeer(address, expectedID, info)
}

// ObservePeer consumes the folder service's response on an authenticated
// download link. As with discovery, this grants no access to any folder.
func (m *Manager) ObservePeer(address string, info *pb.SessionDevice) {
	if host, port, err := net.SplitHostPort(address); err != nil || host == "" || port == "" {
		return
	}
	_, _ = m.recordPeer(address, "", info)
}

func folderPeer(address string, info *pb.SessionDevice) (Peer, error) {
	if info == nil || !validHex(info.Id, 16) || !validLabel(info.Name) || info.Protocol != Protocol || info.Port == 0 || info.Port > 65535 {
		return Peer{}, fmt.Errorf("device does not support this transfer-session protocol")
	}
	mode := info.ReceiveMode
	if mode == "" {
		mode = "manual"
	}
	if mode != "automatic" && mode != "manual" && mode != "off" || info.ReceiveFolder != "" && !validLabel(info.ReceiveFolder) || info.ReceiveError != "" && !validLabel(info.ReceiveError) {
		return Peer{}, fmt.Errorf("device returned invalid receiving capabilities")
	}
	return Peer{ID: info.Id, Name: info.Name, Address: address, LastSeen: time.Now(), Compatible: true, ReceiveMode: mode, ReceiveFolder: info.ReceiveFolder, ReceiveError: info.ReceiveError}, nil
}

func (m *Manager) recordPeer(address, expectedID string, info *pb.SessionDevice) (Peer, error) {
	p, err := folderPeer(address, info)
	if err != nil {
		return Peer{}, err
	}
	if expectedID != "" && info.Id != expectedID {
		return Peer{}, fmt.Errorf("advertised device identity does not match its endpoint")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Peer{}, fmt.Errorf("GoSync is stopping")
	}
	if info.Id == m.device.ID {
		return Peer{}, fmt.Errorf("this is the local GoSync device")
	}
	m.peers[p.ID] = p
	// Refresh saved endpoints after DHCP/restart without changing participant identity.
	for _, r := range m.jobs {
		if r.saved.Session.Source.ID == p.ID {
			r.saved.Session.Source = p
		}
		for i := range r.saved.Session.Participants {
			if r.saved.Session.Participants[i].Peer.ID == p.ID {
				r.saved.Session.Participants[i].Peer = p
			}
		}
	}
	return p, nil
}
