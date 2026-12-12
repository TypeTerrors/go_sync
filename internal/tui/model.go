package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	sessions "github.com/TypeTerrors/go_sync/internal/sessionmodel"
	"github.com/TypeTerrors/go_sync/internal/version"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type page uint8

const (
	homePage page = iota
	folderPage
	peersPage
	reviewPage
	detailPage
	confirmPage
)

type snapshotMsg struct {
	value sessions.Snapshot
	err   error
}
type tickMsg struct{}
type directoryMsg struct {
	version uint64
	path    string
	items   []list.Item
	err     error
}
type chosenFolderMsg struct {
	path string
	err  error
}
type resultMsg struct {
	id  string
	err error
}

type row struct {
	id, title, description string
	compatible             bool
}

func (r row) Title() string       { return clean(r.title) }
func (r row) Description() string { return clean(r.description) }
func (r row) FilterValue() string { return clean(r.title + " " + r.description) }

type rate struct{ sent, received float64 }
type model struct {
	ctx                    context.Context
	client                 Client
	page                   page
	width, height          int
	value                  sessions.Snapshot
	rates                  map[string]rate
	lastResponse           time.Time
	problem, notice        string
	busy                   bool
	spinner                spinner.Model
	rows                   list.Model
	peers                  list.Model
	directories            list.Model
	path                   textinput.Model
	pathFocused            bool
	directory              string
	source                 string
	selected               map[string]bool
	peerCache              map[string]sessions.Peer
	currentID, acceptingID string
	confirmAction          string
	initialNew             bool
	polling                bool
	directoryVersion       uint64
	scroll                 int
	permanentRunning       bool
	buildVersion           string
}

func newList() list.Model {
	delegate := list.NewDefaultDelegate()
	delegate.SetSpacing(0)
	m := list.New(nil, delegate, 74, 10)
	m.SetShowTitle(false)
	m.SetShowStatusBar(false)
	m.SetShowHelp(false)
	m.SetShowPagination(true)
	m.DisableQuitKeybindings()
	return m
}

func newModel(ctx context.Context, client Client, options Options) model {
	input := textinput.New()
	input.Placeholder = "Absolute folder path"
	input.CharLimit = 4096
	input.Prompt = "Folder: "
	s := spinner.New()
	s.Spinner = spinner.Dot
	m := model{ctx: ctx, client: client, width: 80, height: 26, page: homePage,
		spinner: s, rows: newList(), peers: newList(), directories: newList(), path: input,
		selected: map[string]bool{}, peerCache: map[string]sessions.Peer{}, rates: map[string]rate{},
		currentID: options.SessionID, initialNew: options.StartAtNew, polling: true, buildVersion: version.Label()}
	m.directories.SetFilteringEnabled(false)
	if options.SessionID != "" {
		m.page = detailPage
	}
	return m
}

func (m model) Init() tea.Cmd { return tea.Batch(m.poll(), nextPoll(), m.spinner.Tick) }

func (m *model) requestSnapshot() tea.Cmd {
	if m.polling {
		return nil
	}
	m.polling = true
	return m.poll()
}
func (m model) poll() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 5*time.Second)
		defer cancel()
		value, err := m.client.Snapshot(ctx)
		if err == nil && value.Protocol != sessions.Protocol {
			err = fmt.Errorf("the daemon uses an unsupported session protocol; update and restart GoSync")
		}
		return snapshotMsg{value, err}
	}
}
func nextPoll() tea.Cmd { return tea.Tick(time.Second, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *model) refreshLists() {
	oldSession := selectedID(m.rows)
	oldPeer := selectedID(m.peers)
	jobs := append([]sessions.Session(nil), m.value.Sessions...)
	sort.Slice(jobs, func(i, j int) bool {
		if jobs[i].Created.Equal(jobs[j].Created) {
			return jobs[i].ID < jobs[j].ID
		}
		return jobs[i].Created.After(jobs[j].Created)
	})
	items := make([]list.Item, 0, len(jobs))
	for _, s := range jobs {
		label := s.Label
		if label == "" {
			label = filepath.Base(s.Folder)
		}
		if label == "." || label == "" {
			label = s.ID
		}
		items = append(items, row{id: s.ID, title: label + " · " + s.State,
			description: s.Role + " · " + s.Folder + " · " + shortID(s.ID)})
	}
	replaceRows(&m.rows, items, oldSession)
	peers := append([]sessions.Peer(nil), m.value.Peers...)
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].Name == peers[j].Name {
			return peers[i].ID < peers[j].ID
		}
		return peers[i].Name < peers[j].Name
	})
	items = nil
	for _, p := range peers {
		m.peerCache[p.ID] = p
		mark := "[ ] "
		if m.selected[p.ID] {
			mark = "[x] "
		}
		state := peerDescription(p)
		if !p.Compatible {
			state = "Session protocol unsupported"
		}
		items = append(items, row{id: p.ID, title: mark + p.Name, description: state + " · " + p.Address, compatible: canSelectPeer(p)})
	}
	replaceRows(&m.peers, items, oldPeer)
}
func selectedID(l list.Model) string {
	if r, ok := l.SelectedItem().(row); ok {
		return r.id
	}
	return ""
}
func peerDescription(p sessions.Peer) string {
	delivery := receiveDescription(p)
	if p.LastSeen.IsZero() {
		return delivery + " · reachability not measured"
	}
	age := time.Since(p.LastSeen)
	if age < 0 {
		age = 0
	}
	return delivery + " · last reached " + age.Round(time.Second).String() + " ago"
}

func canSelectPeer(p sessions.Peer) bool {
	if !p.Compatible || p.ReceiveError != "" {
		return false
	}
	return p.ReceiveMode == "automatic" || p.ReceiveMode == "manual" || p.ReceiveMode == ""
}

func receiveDescription(p sessions.Peer) string {
	if p.ReceiveError != "" {
		return "Incoming unavailable: " + clean(p.ReceiveError)
	}
	switch p.ReceiveMode {
	case "automatic":
		folder := p.ReceiveFolder
		if folder == "" {
			folder = "incoming folder"
		}
		return "Automatic → " + clean(folder) + " / new transfer folder"
	case "off":
		return "Incoming transfers disabled"
	case "manual", "":
		return "Manual approval required (older peer or explicit setting)"
	default:
		return "Unsupported receiving mode"
	}
}
func reselect(l *list.Model, id string) {
	for i, item := range l.VisibleItems() {
		if r, ok := item.(row); ok && r.id == id {
			l.Select(i)
			return
		}
	}
}

// SetItems returns a pure filter command while a query is active. Apply it
// to the owning list before restoring selection. A bare FilterMatchesMsg has
// no list ID and can otherwise land on another page after a snapshot.
func replaceRows(l *list.Model, items []list.Item, id string) {
	if match := l.SetItems(items); match != nil {
		*l, _ = l.Update(match())
		l.SetSize(l.Width(), l.Height())
	}
	reselect(l, id)
}

func updateList(l *list.Model, msg tea.Msg) tea.Cmd {
	previous := l.FilterValue()
	next, cmd := l.Update(msg)
	*l = next
	if l.SettingFilter() && previous != l.FilterValue() {
		// Discard the asynchronous match command for this edit. The
		// bounded session and peer lists can be filtered in one update.
		replaceRows(l, l.Items(), "")
		l.GoToStart()
		return textinput.Blink
	}
	return cmd
}

func clearFilter(l *list.Model) bool {
	if l.FilterState() != list.FilterApplied {
		return false
	}
	selected := selectedID(*l)
	l.ResetFilter()
	reselect(l, selected)
	return true
}

func (m *model) updateRates(value sessions.Snapshot) {
	m.rates = map[string]rate{}
	seconds := value.Updated.Sub(m.value.Updated).Seconds()
	if value.PID == m.value.PID && seconds > 0 && seconds < 30 {
		old := map[string]sessions.Session{}
		for _, s := range m.value.Sessions {
			old[s.ID] = s
		}
		for _, s := range value.Sessions {
			before, exists := old[s.ID]
			if !exists || before.MetricsGeneration == "" || s.MetricsGeneration != before.MetricsGeneration {
				continue
			}
			sent, received := s.Metrics.PayloadSent-before.Metrics.PayloadSent, s.Metrics.PayloadReceived-before.Metrics.PayloadReceived
			if sent >= 0 && received >= 0 {
				m.rates[s.ID] = rate{float64(sent) / seconds, float64(received) / seconds}
			}
		}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var commands []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = max(24, msg.Width), max(12, msg.Height)
		for _, l := range []*list.Model{&m.rows, &m.peers, &m.directories} {
			l.SetSize(max(16, m.width-6), max(3, m.height-16))
		}
		m.path.Width = max(12, m.width-16)
	case tickMsg:
		command := m.requestSnapshot()
		return m, tea.Batch(nextPoll(), command)
	case snapshotMsg:
		m.polling = false
		if msg.err != nil {
			m.problem = "Daemon unavailable: " + clean(msg.err.Error()) + ". Start the existing GoSync service from Settings."
			m.rates = map[string]rate{}
		} else {
			m.updateRates(msg.value)
			m.value = msg.value
			m.lastResponse = time.Now()
			if strings.HasPrefix(m.problem, "Daemon unavailable:") {
				m.problem = ""
			}
			m.refreshLists()
			if m.initialNew {
				m.initialNew = false
				commands = append(commands, m.openFolder(""))
			}
		}
	case directoryMsg:
		if m.page != folderPage || msg.version != m.directoryVersion {
			return m, nil
		}
		if msg.err != nil {
			m.problem = clean(msg.err.Error())
			break
		}
		m.directory = msg.path
		m.problem = ""
		m.path.SetValue(msg.path)
		m.path.CursorEnd()
		commands = append(commands, m.directories.SetItems(msg.items))
		m.directories.Select(0)
	case chosenFolderMsg:
		m.busy = false
		if msg.err != nil {
			m.problem = clean(msg.err.Error())
			break
		}
		m.problem = ""
		if m.acceptingID != "" {
			if !m.ready() {
				m.problem = "Wait for a fresh daemon connection before accepting."
				break
			}
			id, path := m.acceptingID, msg.path
			m.busy = true
			return m, m.perform(func(ctx context.Context) (string, error) { s, e := m.client.Accept(ctx, id, path); return s.ID, e })
		}
		m.source = msg.path
		m.page = peersPage
	case resultMsg:
		m.busy = false
		if msg.err != nil {
			m.problem = clean(msg.err.Error())
			if m.page == confirmPage {
				m.page = detailPage
				if m.confirmAction == "permanent" {
					m.page = homePage
				}
			}
			break
		}
		m.problem = ""
		m.notice = "Request accepted. Live state below comes from the daemon."
		if msg.id != "" {
			m.currentID = msg.id
			m.page = detailPage
		} else if m.confirmAction == "permanent" {
			m.page = homePage
		}
		m.scroll = 0
		commands = append(commands, m.requestSnapshot())
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		editing := (m.page == folderPage && m.pathFocused) || (m.page == peersPage && m.peers.FilterState() == list.Filtering) || (m.page == homePage && m.rows.FilterState() == list.Filtering)
		if msg.String() == "q" && !editing {
			return m, tea.Quit
		}
		if m.busy {
			return m, nil
		}
		if msg.String() == "pgdown" || msg.String() == "pgup" {
			step := max(1, m.height-6)
			if msg.String() == "pgdown" {
				m.scroll = min(m.scroll+step, max(0, len(m.contentLines())-m.bodyHeight()))
			} else {
				m.scroll = max(0, m.scroll-step)
			}
			return m, nil
		}
		if m.page == folderPage && m.pathFocused {
			switch msg.String() {
			case "tab", "esc":
				m.pathFocused = false
				m.path.Blur()
				return m, nil
			case "enter":
				m.busy = true
				return m, chooseDirectory(m.path.Value())
			case "ctrl+n":
				command := m.requestDirectory(m.path.Value(), true)
				return m, command
			}
			var command tea.Cmd
			m.path, command = m.path.Update(msg)
			return m, command
		}
		if editing {
			break
		}
		if msg.String() == "esc" {
			if m.page == homePage && clearFilter(&m.rows) || m.page == peersPage && clearFilter(&m.peers) {
				return m, nil
			}
			switch m.page {
			case confirmPage:
				m.page = detailPage
				if m.confirmAction == "permanent" {
					m.page = homePage
				}
			case folderPage:
				if m.acceptingID != "" {
					m.page = detailPage
				} else {
					m.page = homePage
				}
			case peersPage:
				m.page = folderPage
			case reviewPage:
				m.page = peersPage
			default:
				m.page = homePage
			}
			m.problem = ""
			m.scroll = 0
			return m, nil
		}
		if m.page == detailPage || m.page == reviewPage || m.page == confirmPage {
			switch msg.String() {
			case "down", "j":
				m.scroll = min(m.scroll+1, max(0, len(m.contentLines())-m.bodyHeight()))
				return m, nil
			case "up", "k":
				m.scroll = max(0, m.scroll-1)
				return m, nil
			case "home":
				m.scroll = 0
				return m, nil
			}
		}
		switch m.page {
		case homePage:
			switch msg.String() {
			case "n":
				command := m.openFolder("")
				return m, command
			case "p":
				if _, ok := m.client.(interface {
					Permanent(context.Context, bool) error
				}); ok && m.value.Permanent != nil && m.value.Permanent.Configured {
					m.confirmAction = "permanent"
					m.permanentRunning = !m.value.Permanent.Running
					m.page = confirmPage
				}
				return m, nil
			case "enter":
				if id := selectedID(m.rows); id != "" {
					m.currentID = id
					m.page = detailPage
					m.notice = ""
					m.scroll = 0
				}
				return m, nil
			case "r":
				command := m.requestSnapshot()
				return m, command
			}
		case folderPage:
			switch msg.String() {
			case "tab":
				m.pathFocused = true
				command := m.path.Focus()
				return m, command
			case "ctrl+s":
				m.busy = true
				return m, chooseDirectory(m.directory)
			case "enter":
				if item, ok := m.directories.SelectedItem().(row); ok {
					if item.id == m.directory {
						m.busy = true
						return m, chooseDirectory(m.directory)
					}
					command := m.requestDirectory(item.id, false)
					return m, command
				}
			case "left", "backspace":
				command := m.requestDirectory(filepath.Dir(m.directory), false)
				return m, command
			case "r":
				command := m.requestDirectory(m.directory, false)
				return m, command
			}
		case peersPage:
			switch msg.String() {
			case " ":
				if p, ok := m.peers.SelectedItem().(row); ok && p.compatible {
					m.selected[p.id] = !m.selected[p.id]
				} else {
					m.problem = "This peer cannot receive right now; check its incoming-folder settings."
				}
				m.refreshLists()
				return m, nil
			case "enter":
				if len(m.selectedPeers()) == 0 {
					m.problem = "Select at least one compatible receiver with Space."
				} else {
					m.page = reviewPage
					m.problem = ""
					m.scroll = 0
				}
				return m, nil
			}
		case reviewPage:
			if msg.String() == "enter" {
				if !m.ready() {
					m.problem = "Wait for a fresh daemon connection before starting."
					return m, nil
				}
				for _, id := range m.selectedPeers() {
					if !m.peerAvailable(id) {
						m.problem = "A selected receiver is no longer available. Go back to review the selection."
						return m, nil
					}
				}
				req := sessions.CreateRequest{Folder: m.source, Label: filepath.Base(m.source), Peers: m.selectedPeers()}
				m.busy = true
				return m, m.perform(func(ctx context.Context) (string, error) { s, e := m.client.Create(ctx, req); return s.ID, e })
			}
		case detailPage:
			s, found := m.current()
			if !found {
				break
			}
			switch msg.String() {
			case "a":
				if s.Role == "receive" && s.Folder == "" && s.State == "offered" && m.manualReceiving() {
					command := m.openFolder(s.ID)
					return m, command
				}
			case "f":
				if s.Role == "send" && s.State != "complete" && s.State != "canceled" {
					m.confirmAction = "finish"
					m.page = confirmPage
					m.scroll = 0
				}
			case "c":
				if s.State != "complete" && s.State != "canceled" {
					m.confirmAction = "cancel"
					m.page = confirmPage
					m.scroll = 0
				}
			case "r":
				id := s.ID
				if !canResume(s) {
					return m, nil
				}
				if !m.ready() {
					m.problem = "Wait for a fresh daemon connection before resuming."
					return m, nil
				}
				m.busy = true
				return m, m.perform(func(ctx context.Context) (string, error) { return id, m.client.Resume(ctx, id) })
			}
		case confirmPage:
			if msg.String() == "enter" {
				if !m.ready() {
					m.problem = "Wait for a fresh daemon connection before changing a job."
					return m, nil
				}
				id, action := m.currentID, m.confirmAction
				m.busy = true
				return m, m.perform(func(ctx context.Context) (string, error) {
					if action == "permanent" {
						client, ok := m.client.(interface {
							Permanent(context.Context, bool) error
						})
						if !ok {
							return "", fmt.Errorf("this daemon cannot manage permanent sync independently")
						}
						return "", client.Permanent(ctx, m.permanentRunning)
					}
					if action == "finish" {
						return id, m.client.Finish(ctx, id)
					}
					return id, m.client.Cancel(ctx, id)
				})
			}
		}
	}
	var command tea.Cmd
	m.spinner, command = m.spinner.Update(msg)
	commands = append(commands, command)
	switch m.page {
	case homePage:
		command = updateList(&m.rows, msg)
	case peersPage:
		command = updateList(&m.peers, msg)
	case folderPage:
		m.directories, command = m.directories.Update(msg)
	default:
		command = nil
	}
	commands = append(commands, command)
	return m, tea.Batch(commands...)
}

func (m *model) openFolder(accepting string) tea.Cmd {
	m.initialNew = false
	m.page = folderPage
	m.acceptingID = accepting
	m.pathFocused = false
	m.path.Blur()
	m.problem = ""
	m.notice = ""
	m.scroll = 0
	if accepting == "" {
		m.selected = map[string]bool{}
		m.source = ""
	}
	path, err := os.UserHomeDir()
	if err != nil {
		path = "."
	}
	if m.directory != "" {
		path = m.directory
	}
	return m.requestDirectory(path, false)
}
func (m *model) requestDirectory(path string, create bool) tea.Cmd {
	m.directoryVersion++
	version := m.directoryVersion
	command := readDirectory(path, create)
	return func() tea.Msg { result := command().(directoryMsg); result.version = version; return result }
}
func (m model) perform(action func(context.Context) (string, error)) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 2*time.Minute)
		defer cancel()
		id, err := action(ctx)
		return resultMsg{id, err}
	}
}
func (m model) ready() bool {
	age := time.Since(m.value.Updated)
	return m.value.PID > 0 && !m.lastResponse.IsZero() && time.Since(m.lastResponse) < 8*time.Second && age >= -5*time.Second && age < 8*time.Second && !strings.HasPrefix(m.problem, "Daemon unavailable:")
}
func (m model) selectedPeers() []string {
	var ids []string
	for id, on := range m.selected {
		if on {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
func (m model) peerAvailable(id string) bool {
	for _, p := range m.value.Peers {
		if p.ID == id {
			return canSelectPeer(p)
		}
	}
	return false
}

func (m model) manualReceiving() bool {
	return m.value.Receiving == nil || m.value.Receiving.Mode == "manual"
}
func (m model) current() (sessions.Session, bool) {
	for _, s := range m.value.Sessions {
		if s.ID == m.currentID {
			return s, true
		}
	}
	return sessions.Session{}, false
}
func canResume(s sessions.Session) bool {
	return s.State == "canceled" || s.State == "attention" || s.State == "interrupted"
}
