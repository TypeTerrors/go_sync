package cascade

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/tui"
	"github.com/TypeTerrors/go_sync/internal/version"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	pageMain = iota
	pageMenu
	pagePeers
	pageSettings
	pageReceiving
	pageSources
	pageConnection
	pageTour
	pagePeerSettings
)

type navigation struct {
	remote                  peerSettingsPage
	receiving               receivingPage
	folders                 tea.Model
	showFolders             bool
	page, menuRow           int
	settingsRow, tourStep   int
	actions                 []menuAction
	returnToInput           bool
	inspectID, savedPeer    string
	host                    control.Activity
	hostError, catalogError error
	arrival                 string
	arrivalUntil            time.Time
}

func RunFolders(ctx context.Context, c *control.Client, settings catalog.Settings, loadErr error, options tui.Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newModel(ctx, c, settings, catalog.Search)
	m.folders = tui.New(ctx, c, options)
	m.showFolders = true
	m.catalogError = loadErr
	_, err := runProgram(ctx, m)
	return err
}

// Route asynchronous folder commands back to their own model even when the
// user has switched pages. In particular, a file picker finishing a directory
// read must never replace an active search or move the download selection.
type folderMessage struct{ message tea.Msg }

func folderCommand(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		switch v := msg.(type) {
		case nil:
			return nil
		case tea.QuitMsg:
			return folderExit{}
		case tea.BatchMsg:
			batch := make(tea.BatchMsg, 0, len(v))
			for _, c := range v {
				if c != nil {
					batch = append(batch, folderCommand(c))
				}
			}
			return batch
		}
		return folderMessage{msg}
	}
}

func (m *model) updateFolder(msg tea.Msg) tea.Cmd {
	if m.folders == nil {
		return nil
	}
	var cmd tea.Cmd
	m.folders, cmd = m.folders.Update(msg)
	return folderCommand(cmd)
}

func newArrival(before, after dm.Snapshot) (dm.Job, bool) {
	if before.Device.ID != "" && len(after.Jobs) > 0 {
		j := after.Jobs[0]
		if j.Origin != after.Device.ID && !slices.ContainsFunc(before.Jobs, func(old dm.Job) bool { return old.ID == j.ID }) {
			return j, true
		}
	}
	return dm.Job{}, false
}

type hostMessage struct {
	host control.Activity
	err  error
}

func (m model) readHost() tea.Msg {
	c, ok := m.client.(interface {
		Activity(context.Context) (control.Activity, error)
	})
	if !ok {
		return hostMessage{err: control.ErrUnavailable}
	}
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	p, err := c.Activity(ctx)
	return hostMessage{p, err}
}

func (m model) peerIndex(peers []dm.Peer) int {
	return max(0, slices.IndexFunc(peers, func(p dm.Peer) bool { return p.ID == m.inspectID }))
}

func (m *model) navigate(k tea.KeyMsg) tea.Cmd {
	key := k.String()
	m.savedPeer = ""
	if m.page == pagePeerSettings {
		if key != "f2" || m.remote.applying {
			return m.peerSettingsKey(k)
		}
		m.closePeerSettings()
	}
	if m.page == pagePeers && m.options != nil && m.options.preference {
		if key != "f2" {
			return m.optionKey(key)
		}
		m.options = nil
	}
	if key == "f2" {
		if m.page == pageMenu {
			m.page = pageMain
			return nil
		}
		if m.page == pageSources {
			m.disabled = nil
		}
		m.menuRow = 0
		if m.showFolders {
			m.menuRow = 1
		}
		m.actions = m.downloadActions()
		m.page = pageMenu
		return m.readHost
	}
	if m.page == pageMain && m.showFolders {
		return m.updateFolder(k)
	}
	switch key {
	case "esc":
		if m.page == pageSources {
			m.disabled = nil
		}
		if m.page == pageConnection || m.page == pageSources {
			m.page = pageSettings
			return nil
		}
		m.page = pageMain
		return nil
	case "q":
		return m.requestExit()
	}
	switch m.page {
	case pageTour:
		m.tourKey(key)
	case pageMenu:
		switch key {
		case "f1":
			return m.startKey(key)
		case "up", "down":
			n := 4 + len(m.actions)
			m.menuRow = (m.menuRow + step(key) + n) % n
		case "1", "2", "3", "4":
			m.menuRow = int(key[0] - '1')
			fallthrough
		case "enter":
			switch m.menuRow {
			case 0:
				if m.catalogError != nil {
					return nil
				}
				m.page, m.showFolders = pageMain, false
			case 1:
				if m.downloadsOnly() {
					return m.startKey("f1")
				}
				if m.folders == nil {
					c, ok := m.client.(tui.Client)
					if !ok {
						m.hostError = control.ErrUnavailable
						return nil
					}
					m.folders = tui.New(m.ctx, c, tui.Options{})
					m.page, m.showFolders = pageMain, true
					sizeCmd := m.updateFolder(tea.WindowSizeMsg{Width: m.width, Height: m.height})
					return tea.Batch(folderCommand(m.folders.Init()), sizeCmd)
				}
				m.page, m.showFolders = pageMain, true
			case 2:
				m.page = pagePeers
			case 3:
				m.page = pageSettings
				m.settingsRow = m.firstSetting()
				return m.readHost
			default:
				return m.runMenuAction(m.actions[m.menuRow-4])
			}
		default:
			for _, action := range m.actions {
				if action.key == key {
					return m.runMenuAction(action)
				}
			}
		}
	case pagePeers:
		return m.peersKey(key)
	case pageSettings:
		switch key {
		case "p":
			if m.setupOptions.Profiles != nil && m.setupOptions.Apply != nil {
				m.settingsRow = settingSetup
				cmd := m.openSetting()
				m.wizard.openProfiles()
				return cmd
			}
		case "up", "down":
			start := m.firstSetting()
			count := settingCount - start
			if m.setupOptions.Apply == nil {
				count--
			}
			m.settingsRow = start + (m.settingsRow-start+step(key)+count)%count
		case "d":
			if m.interactive() {
				return nil
			}
			m.settingsRow = settingDestinations
			return m.openSetting()
		case "s":
			m.settingsRow = settingSources
			return m.openSetting()
		case "enter":
			return m.openSetting()
		case "r":
			return m.readHost
		}
	case pageSources:
		m.notice = ""
		cmd := m.sourceKey(key)
		if m.disabled == nil {
			m.page = pageSettings
		}
		return cmd
	case pageConnection:
		if key == "r" {
			return m.readHost
		}
	}
	return nil
}

func (m model) navigationView() string {
	lines := make([]string, m.height)
	w := m.width
	lines[0] = ends(hot("▞▞ GOSYNC")+"   "+strong(text, clean(m.snap.Device.Name, 26)), dim(version.Label()), w)
	lines[1], lines[m.height-2] = rule(w), rule(w)
	body := lines[2 : m.height-2]
	footer := hints("F2", "Menu", "Esc", "Back", "q", m.exitLabel())
	switch m.page {
	case pageMenu:
		body[0] = hot("  Menu")
		titles := []string{"Downloads", "Folder Transfers", "Peers", "Settings"}
		descriptions := []string{"Search, paste a link or view progress", "Send a folder or manage sync", "See devices and choose their folders", "Receiving, folders and search sources"}
		if m.interactive() {
			descriptions[3] = "Search sources and connection details"
		}
		if m.downloadsOnly() {
			titles[1] = "Quick tour"
			descriptions[1] = "See how downloads and copies work"
		}
		stride := 1
		if len(body) >= 21 {
			stride = 2
		}
		note := 2 + 4*stride
		menuLine := func(row string, i int) string {
			marker := "  "
			if m.menuRow == i {
				marker = "› "
			}
			return selectLine(marker+row, m.menuRow == i, w)
		}
		for i, title := range titles {
			row := pad(fmt.Sprintf("%d   %s", i+1, title), 24) + descriptions[i]
			body[2+i*stride] = menuLine(row, i)
		}
		if len(m.actions) > 0 {
			body[note+1] = hot("  Actions")
			for i, a := range m.actions {
				row := pad(a.hint, 7) + a.title
				body[note+2+i] = menuLine(row, 4+i)
			}
		}
		footer = hints("↑↓", "Choose", "Enter", "Open", "Esc", "Back")
		if m.catalogError != nil {
			body[note] = hot(clean(m.catalogError.Error(), w))
		}

		if m.host.PID > 0 {
			body[len(body)-2] = dim(fmt.Sprintf("  %d downloading   ·   %d mirroring   ·   %d need attention", m.host.Downloads.Active, m.host.Downloads.Mirroring, m.host.Downloads.Attention+m.host.PendingTransfers))
		}
	case pagePeers:
		footer = m.peersView(body)
	case pagePeerSettings:
		footer = m.peerSettingsView(body)
	case pageReceiving:
		footer = m.receivingView(body)
	case pageTour:
		footer = m.tourView(body)
	case pageSettings:
		footer = m.settingsView(body)
	case pageConnection:
		footer = m.connectionView(body)
	case pageSources:
		m.sourceScreen(body)
		if m.notice != "" {
			body[len(body)-1] = hot(clean(m.notice, w))
		}
		footer = hints("↑↓", "Choose", "Space", "Toggle", "a", "All", "Enter", "Save", "Esc", "Cancel")
	}
	if m.connectionError != "" {
		lines[m.height-2] = hot(m.connectionError)
	}
	lines[m.height-1] = footer
	return canvas(lines, w)
}
