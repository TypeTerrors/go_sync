// Package cascade implements the downloads screen. The local daemon owns jobs
// so that closing a terminal or losing an SSH session leaves transfers running.
package cascade

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	searchView = iota
	splitView
	transferView
)

type Client interface {
	DownloadView(context.Context, string) (dm.Snapshot, error)
	Download(context.Context, dm.Request) (string, error)
}

type Search func(context.Context, catalog.Settings, string) <-chan catalog.Batch

type model struct {
	initial      tea.Cmd
	exit         *exitPrompt
	setupOptions SetupOptions
	wizard       *wizard
	switchTo     *SavedProfile
	navigation
	routing
	ctx                                          context.Context
	client                                       Client
	search                                       Search
	settings                                     catalog.Settings
	width, height                                int
	layout                                       int
	input                                        textinput.Model
	query                                        string
	searching, submitted                         bool
	cancelSearch                                 context.CancelFunc
	generation                                   int
	batches                                      <-chan catalog.Batch
	failures                                     []string
	sourceErrors                                 map[string]string
	results, filtered                            []catalog.Result
	order                                        catalog.Sort
	row, category, sourceRow, targetRow          int
	marked                                       map[string]bool
	disabled                                     map[string]bool
	draftSFW                                     bool
	targets                                      map[string]bool
	sidebar, transfer, detail, selectPeers, help bool
	files                                        bool
	history                                      bool
	historyID                                    string
	confirm                                      *dm.Request
	fileRow, zoomOffset                          int
	pendingID                                    string
	targetDraft                                  map[string]bool
	picker                                       *filepicker.Model
	pending                                      []dm.Request
	snap                                         dm.Snapshot
	jobID, deviceID                              string
	tree                                         []node
	notice, connectionError                      string
	queuedUntil                                  time.Time
	busy                                         bool
}

func newModel(ctx context.Context, client Client, settings catalog.Settings, search Search) model {
	field := textinput.New()
	field.Prompt = ""
	field.Placeholder = "Search or paste a magnet, info hash or URL"
	field.Width = 54
	field.CharLimit = 32 << 10
	field.Focus()
	return model{ctx: ctx, client: client, settings: settings, search: search, layout: splitView, input: field,
		width: 92, height: 27, marked: map[string]bool{}, targets: map[string]bool{}}
}

func Run(ctx context.Context, client Client, settings catalog.Settings, search Search) error {
	_, err := RunAt(ctx, client, settings, search, Focus{}, SetupOptions{})
	return err
}

// Focus opens the exact Activity row selected in the desktop app.
type Focus struct {
	JobID, DeviceID string
	Receiver        *dm.Peer
}

func RunAt(ctx context.Context, client Client, settings catalog.Settings, search Search, focus Focus, setup SetupOptions) (*SavedProfile, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newModel(ctx, client, settings, search)
	m.setupOptions = setup
	if focus.Receiver != nil {
		m.input.Blur()
		m.initial = m.openPeerSettings(*focus.Receiver)
	} else if focus.JobID != "" {
		m.input.Blur()
		m.layout, m.transfer, m.jobID, m.deviceID = transferView, true, focus.JobID, focus.DeviceID
	}
	return runProgram(ctx, m)
}

func runProgram(ctx context.Context, m model) (*SavedProfile, error) {
	last, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithoutSignalHandler(), tea.WithContext(ctx)).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	return last.(model).switchTo, nil
}

type snapshotMsg struct {
	snapshot dm.Snapshot
	err      error
}
type actionMsg struct {
	id, action      string
	count, existing int
	err             error
}
type batchMsg struct {
	generation int
	batch      catalog.Batch
	done       bool
}

func (m model) poll() tea.Msg {
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	snapshot, err := m.client.DownloadView(ctx, m.jobID)
	return snapshotMsg{snapshot, err}
}

func (m model) Init() tea.Cmd {
	// The compact transfer snapshot doesn't include the host's local-only
	// policy. Read it on launch, even if the user never opens Settings.
	if m.folders != nil {
		return tea.Batch(textinput.Blink, m.poll, m.readHost, m.initial, folderCommand(m.folders.Init()))
	}
	return tea.Batch(textinput.Blink, m.poll, m.readHost, m.initial)
}

func (m model) job() dm.Job {
	for _, j := range m.snap.Jobs {
		if j.ID == m.jobID {
			return j
		}
	}
	return dm.Job{}
}

func (m *model) refresh(snapshot dm.Snapshot) {
	if newest, ok := newArrival(m.snap, snapshot); ok {
		m.arrival = "Incoming · " + newest.Name
		if newest.State == dm.Offered {
			m.arrival = "Needs approval · " + newest.Name + " · j Jobs"
		}
		m.arrivalUntil = time.Now().Add(5 * time.Second)
	}
	target := ""
	if m.selectPeers && m.targetRow > 0 {
		if peers := m.routePeers(); m.targetRow <= len(peers) {
			target = peers[m.targetRow-1].ID
		}
	}
	if m.pendingID != "" && slices.ContainsFunc(snapshot.Jobs, func(j dm.Job) bool { return j.ID == m.pendingID }) {
		m.jobID, m.pendingID = m.pendingID, ""
	} else if len(snapshot.Jobs) > 0 && m.pendingID == "" && !m.transfer && !m.files && !m.history && !m.input.Focused() && !m.selectPeers && m.review == nil && m.options == nil && m.page == pageMain && m.picker == nil && m.confirm == nil && terminal(m.job()) {
		// A receiver can sit at a blank search box for hours. Bring a new
		// arrival into view without interrupting someone inspecting a job.
		newest := snapshot.Jobs[0]
		if !slices.ContainsFunc(m.snap.Jobs, func(j dm.Job) bool { return j.ID == newest.ID }) {
			m.jobID, m.deviceID = newest.ID, snapshot.Device.ID
		}
	}
	m.snap = snapshot
	if m.review != nil {
		// The recipients and folders are frozen. Availability can still
		// change while the origin is checking the list.
		peers := m.visiblePeers()
		for i := range m.review.rows {
			row := &m.review.rows[i]
			row.peer.Online = false
			if j := slices.IndexFunc(peers, func(p dm.Peer) bool { return p.ID == row.peer.ID }); j >= 0 {
				row.peer = peers[j]
			}
		}
	}
	if m.interactive() && m.settingsRow < settingSources {
		m.settingsRow = settingSources
	}
	if len(snapshot.Jobs) == 0 {
		m.files = false
		m.jobID = ""
	}
	if m.job().ID == "" && len(m.snap.Jobs) > 0 {
		m.jobID = m.snap.Jobs[0].ID
		for _, j := range m.snap.Jobs {
			if !terminal(j) {
				m.jobID = j.ID
				break
			}
		}
	}
	m.tree = treeFor(m.job())
	if m.job().Device(m.deviceID).ID == "" {
		m.deviceID = m.snap.Device.ID
	}
	if m.selectPeers {
		peers := m.routePeers()
		m.targetRow = min(m.targetRow, len(peers))
		if target != "" {
			m.targetRow = slices.IndexFunc(peers, func(p dm.Peer) bool { return p.ID == target }) + 1
		}
	}
	m.fileRow = max(0, min(m.fileRow, len(m.job().Files)-1))
	if m.history && m.historyRow() < 0 {
		m.historyID = m.jobID
	}
}

func (m *model) filter(keepID string) {
	m.filtered = nil
	m.row = 0
	for _, r := range m.results {
		if m.category != 0 && !slices.Contains(r.Categories, catalog.Categories[m.category]) {
			continue
		}
		if r.ID() == keepID {
			m.row = len(m.filtered)
		}
		m.filtered = append(m.filtered, r)
	}
}

func (m model) selection() catalog.Result {
	if m.row < len(m.filtered) {
		return m.filtered[m.row]
	}
	return catalog.Result{}
}

func (m model) nextBatch() tea.Msg {
	select {
	case b, ok := <-m.batches:
		return batchMsg{generation: m.generation, batch: b, done: !ok}
	case <-m.ctx.Done():
		return nil
	}
}

func (m *model) beginSearch() tea.Cmd {
	if m.cancelSearch != nil {
		m.cancelSearch()
	}
	m.generation++
	m.category = 0
	m.row = 0
	m.results, m.filtered, m.failures = nil, nil, nil
	m.sourceErrors = map[string]string{}
	m.marked = map[string]bool{}
	m.submitted = true
	m.searching = true
	m.notice = ""
	var ctx context.Context
	ctx, m.cancelSearch = context.WithCancel(m.ctx)
	m.batches = m.search(ctx, m.settings, m.query)
	return m.nextBatch
}

func (m *model) send(reqs []dm.Request) tea.Cmd {
	if m.busy || len(reqs) == 0 {
		return nil
	}
	m.busy = true
	ctx, client := m.ctx, m.client
	// Add is idempotent for an unfinished source. Compare IDs from before
	// dispatch, since a poll may see a newly created job before Add returns.
	var known map[string]bool
	if reqs[0].Action == "add" {
		known = make(map[string]bool, len(m.snap.Jobs))
		for _, j := range m.snap.Jobs {
			known[j.ID] = true
		}
	}
	return func() tea.Msg {
		result := actionMsg{action: reqs[0].Action}
		for _, r := range reqs {
			timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
			id, err := client.Download(timeout, r)
			cancel()
			if err != nil {
				result.err = err
				break
			}
			if known != nil {
				if known[id] {
					result.existing++
					if result.id == "" {
						result.id = id
					}
					continue
				}
				known[id] = true
			}
			result.count++
			result.id = id
		}
		return result
	}
}

func (m model) request(source string) dm.Request {
	req := dm.Request{Action: "add", Source: source}
	applyRoutes(&req, m.targets, m.choices)
	return req
}

func (m model) searchRequest(r catalog.Result) dm.Request {
	req := m.request(r.Link)
	req.CheckZIP = catalog.Kind(r.Link) == "Magnet" && !strings.HasSuffix(strings.ToLower(strings.TrimSpace(r.Title)), ".zip")
	return req
}

func (m *model) queue(chooseFolder bool) tea.Cmd {
	var reqs []dm.Request
	for _, r := range m.results {
		if m.marked[r.ID()] {
			reqs = append(reqs, m.searchRequest(r))
		}
	}
	if len(reqs) == 0 && m.selection().ID() != "" {
		reqs = append(reqs, m.searchRequest(m.selection()))
	}
	if len(reqs) == 0 {
		m.notice = "Select a result first"
		return nil
	}
	if chooseFolder {
		return m.pick(reqs)
	}
	return m.submit(reqs)
}

func newPicker(height int, directory bool) *filepicker.Model {
	fp := filepicker.New()
	fp.Cursor = "›"
	fp.CurrentDirectory, _ = os.UserHomeDir()
	if fp.CurrentDirectory == "" {
		fp.CurrentDirectory = "."
	}
	fp.SetHeight(max(4, height-10))
	fp.ShowPermissions = false
	fp.DirAllowed = directory
	fp.FileAllowed = !fp.DirAllowed
	return &fp
}

func (m *model) pick(requests []dm.Request) tea.Cmd {
	m.pending = requests
	m.picker = newPicker(m.height, len(requests) > 0)
	return m.picker.Init()
}

func (m *model) updatePicker(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc":
			m.picker = nil
			m.pending = nil
			return nil
		case "ctrl+d":
			if len(m.pending) > 0 {
				return m.useFolder(m.picker.CurrentDirectory)
			}
		}
	}
	updated, cmd := m.picker.Update(msg)
	m.picker = &updated
	if ok, path := updated.DidSelectFile(msg); ok {
		if len(m.pending) > 0 {
			return m.useFolder(path)
		}
		m.picker = nil
		return m.submit([]dm.Request{m.request(path)})
	}
	return cmd
}

func (m *model) useFolder(path string) tea.Cmd {
	reqs := m.pending
	for i := range reqs {
		reqs[i].Folder = path
	}
	m.picker = nil
	m.pending = nil
	if len(reqs) == 1 && (reqs[0].Action == "accept" || reqs[0].Action == "move" && reqs[0].Confirm) {
		m.confirm = &reqs[0]
		return nil
	}
	return m.submit(reqs)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.wizard != nil {
		switch msg.(type) {
		case tea.KeyMsg, setupTick, setupSaved:
			_, cmd := m.wizard.Update(msg)
			if m.wizard.switchTo != nil {
				// The launcher pins the new default only after the old
				// terminal has passed its normal transfer safety check.
				m.switchTo, m.wizard = m.wizard.switchTo, nil
				cmd = m.requestExit()
				return m, cmd
			}
			if m.wizard.canceled {
				m.wizard = nil
				return m, nil
			}
			return m, cmd
		case tea.WindowSizeMsg:
			m.wizard.Update(msg)
		}
	}
	switch v := msg.(type) {
	case folderExit:
		cmd := m.requestExit()
		return m, cmd
	case exitResult:
		if m.exit == nil || m.exit != v.prompt {
			return m, nil
		}
		if v.err == nil && v.report.CanExit() {
			return m, tea.Quit
		}
		m.exit.checking = false
		m.exit.failed = v.err != nil
		m.exit.report = v.report
		return m, nil
	case preferenceResult:
		m.savedPreference(v)
		return m, nil
	case peerSettingsResult:
		cmd := m.handlePeerSettings(v)
		return m, cmd
	case optionsResult:
		m.receivedOptions(v)
		return m, nil
	case receivingResult:
		cmd := m.receiveResult(v)
		return m, cmd
	case folderMessage:
		cmd := m.updateFolder(v.message)
		return m, cmd
	case hostMessage:
		m.hostError = v.err
		if v.err == nil {
			m.host = v.host
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		m.input.Width = max(10, min(m.width-39, 88))
		if m.picker != nil {
			m.picker.SetHeight(max(4, m.height-10))
		}
		if m.receiving.picker != nil {
			m.receiving.picker.SetHeight(max(4, m.height-10))
		}
		if m.remote.input != nil {
			m.remote.input.Width = max(8, m.width-10)
		}
		cmd := m.updateFolder(v)
		return m, cmd
	case snapshotMsg:
		if !m.queuedUntil.IsZero() && time.Now().After(m.queuedUntil) {
			m.queuedUntil = time.Time{}
			if strings.HasPrefix(m.notice, "Queued ") || strings.HasPrefix(m.notice, "Already in Transfers") {
				m.notice = ""
			}
		}
		interval := 250 * time.Millisecond
		if j := m.job(); j.State == dm.Running || j.State == dm.Verifying {
			interval = 100 * time.Millisecond
		}
		if v.err != nil {
			m.connectionError = "Reconnecting to local service"
			interval = time.Second
		} else {
			m.connectionError = ""
			m.refresh(v.snapshot)
			if m.job().Summary {
				// Selection changed while the previous refresh was in flight.
				return m, m.poll
			}
		}
		return m, tea.Tick(interval, func(time.Time) tea.Msg { return m.poll() })
	case batchMsg:
		if v.generation != m.generation {
			return m, nil
		}
		if v.done {
			m.searching = false
			return m, nil
		}
		if v.batch.Err != nil {
			m.failures = append(m.failures, v.batch.Provider)
			if m.sourceErrors == nil {
				m.sourceErrors = map[string]string{}
			}
			m.sourceErrors[v.batch.Provider] = v.batch.Err.Error()
		}
		selected := m.selection().ID()
		m.results = catalog.Merge(v.batch.AppendTo(m.results), m.order)
		m.filter(selected)
		if !m.transfer && m.detail && m.selection().ID() != selected {
			m.detail = false
		}
		return m, m.nextBatch
	case actionMsg:
		m.queuedUntil = time.Time{}
		m.busy = false
		if v.err != nil {
			m.notice = v.err.Error()
			var existing dm.ExistingJob
			if errors.As(v.err, &existing) {
				m.jobID = existing.ID
				m.pendingID = existing.ID
				m.input.Blur()
				m.transfer, m.layout, m.detail = true, transferView, false
				m.deviceID = m.snap.Device.ID
				m.refresh(m.snap)
			}
			if v.count > 0 {
				m.notice = fmt.Sprintf("Queued %d · %s", v.count, m.notice)
			}
		} else if v.action == "resend" {
			m.notice = "Sharing this file again · same receiver settings"
		} else if v.action == "move" {
			m.notice = "Destination updated · GoSync moves the copy after verification"
		} else if v.action == "add" || v.action == "reroute" {
			m.pendingID = v.id
			m.refresh(m.snap)
			m.deviceID = m.snap.Device.ID
			m.marked = map[string]bool{}
			m.targets = map[string]bool{}
			m.choices = nil
			m.detail = false
			m.queuedUntil = time.Now().Add(4 * time.Second)
			switch {
			case v.existing == 0:
				m.notice = fmt.Sprintf("Queued %d   ·   f Files   ·   3 Transfers", v.count)
			case v.count > 0:
				m.notice = fmt.Sprintf("Queued %d · %d already in Transfers", v.count, v.existing)
			default:
				m.input.Blur()
				m.transfer, m.layout = true, transferView
				m.notice = "Already in Transfers"
				if j := m.job(); j.ID == v.id {
					switch j.State {
					case dm.Paused:
						m.notice += " · p " + resumeLabel(j)
					case dm.Failed:
						m.notice += " · r Retry"
					}
				}
			}
		} else {
			m.notice = ""
		}
		return m, nil
	}
	key, ok := msg.(tea.KeyMsg)
	if m.exit != nil {
		if ok {
			cmd := m.exitKey(key.String())
			return m, cmd
		}
		return m, nil
	}
	if ok && key.String() == "ctrl+c" {
		cmd := m.requestExit()
		return m, cmd
	}
	if m.page == pageReceiving && (!ok || key.String() != "f2") {
		cmd := m.receiveUpdate(msg)
		return m, cmd
	}
	if ok {
		if key.String() == "f2" || m.page != pageMain || m.showFolders {
			cmd := m.navigate(key)
			return m, cmd
		}
	}
	if ok && !m.downloadOverlay() && (key.String() == "f1" || key.String() == "ctrl+p") {
		cmd := m.startKey(key.String())
		return m, cmd
	}
	if m.picker != nil {
		cmd := m.updatePicker(msg)
		return m, cmd
	}
	if m.input.Focused() && !m.downloadOverlay() {
		if ok {
			switch key.String() {
			case "enter", "ctrl+d":
				m.input.Blur()
				q := strings.TrimSpace(m.input.Value())
				if catalog.Direct(q) {
					m.input.SetValue(m.query)
					if key.String() == "ctrl+d" {
						cmd := m.pick([]dm.Request{m.request(q)})
						return m, cmd
					}
					cmd := m.submit([]dm.Request{m.request(q)})
					if m.review != nil {
						m.review.paste = q
					}
					return m, cmd
				}
				if key.String() == "ctrl+d" {
					m.notice = "Paste a link or hash first"
					return m, m.input.Focus()
				}
				m.query = q
				cmd := m.beginSearch()
				return m, cmd
			case "esc":
				m.input.Blur()
				m.input.SetValue(m.query)
				return m, nil
			case "ctrl+o":
				m.input.Blur()
				cmd := m.pick(nil)
				return m, cmd
			case "tab":
				m.input.Blur()
				m.returnToInput = len(m.snap.Jobs) > 0
				if m.returnToInput {
					m.key("tab")
				}
				return m, nil
			}
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	if !ok {
		return m, nil
	}
	wasTransfer := m.transfer
	cmd := m.key(key.String())
	if m.returnToInput && wasTransfer && !m.transfer {
		m.returnToInput = false
		if key.String() == "tab" {
			return m, m.input.Focus()
		}
	}
	return m, cmd
}
