package cascade

import (
	"maps"
	"slices"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
)

func step(key string) int {
	if key == "up" || key == "left" || key == "[" {
		return -1
	}
	return 1
}

func (m *model) key(key string) tea.Cmd {
	m.notice = ""
	if m.options != nil {
		return m.optionKey(key)
	}
	if m.review != nil {
		return m.reviewKey(key)
	}
	if m.confirm != nil {
		r := *m.confirm
		m.confirm = nil
		if key == "y" || key == "a" && r.Action == "accept" {
			return m.send([]dm.Request{r})
		}
		return nil
	}
	if m.history {
		return m.historyKey(key)
	}
	if m.disabled != nil {
		return m.sourceKey(key)
	}
	if m.selectPeers {
		return m.targetKey(key)
	}
	if m.help {
		m.help = false
		return nil
	}
	if m.files {
		switch key {
		case "q":
			return m.requestExit()
		case "f", "esc", "enter":
			m.files = false
		case "home":
			m.fileRow = 0
		case "end":
			m.fileRow = max(0, len(m.job().Files)-1)
		case "up", "down", "pgup", "pgdown":
			delta := step(key)
			if key == "pgup" {
				delta = -max(1, m.height-14)
			}
			if key == "pgdown" {
				delta = max(1, m.height-14)
			}
			m.fileRow = max(0, min(len(m.job().Files)-1, m.fileRow+delta))
		}
		return nil
	}
	switch key {
	case "q":
		return m.requestExit()
	case "f1":
		return m.startKey(key)
	case "?":
		m.help = true
	case "1", "2", "3":
		m.layout = int(key[0] - '1')
		m.transfer = m.layout == transferView
		m.detail = false
	case "b":
		if m.sidebarFits() {
			m.sidebar = !m.sidebar
		} else {
			m.page = pagePeers
		}
	case "j":
		m.history, m.historyID = true, m.jobID
	case "f":
		if m.job().ID != "" {
			m.files = true
			m.fileRow = 0
		}
	case "esc":
		if m.detail {
			m.detail = false
		} else {
			m.layout = splitView
			m.transfer = false
		}
	case "tab":
		m.transfer = !m.transfer
		m.detail = false
		if m.layout != splitView {
			if m.transfer {
				m.layout = transferView
			} else {
				m.layout = searchView
			}
		}
	case "s":
		m.openSources()
		m.detail = false
	case "u":
		m.editTargets()
	case "/":
		m.transfer = false
		m.detail = false
		if m.layout == transferView {
			m.layout = splitView
		}
		return m.input.Focus()
	case "ctrl+o":
		return m.pick(nil)
	case "[", "]":
		jobs := m.snap.Jobs
		if len(jobs) > 0 {
			m.pendingID = ""
			m.detail = false
			i := slices.IndexFunc(jobs, func(j dm.Job) bool { return j.ID == m.jobID })
			m.jobID = jobs[(i+step(key)+len(jobs))%len(jobs)].ID
			m.deviceID = m.snap.Device.ID
			m.tree = treeFor(m.job())
			m.transfer = true
			if m.layout == searchView {
				m.layout = transferView
			}
		}
	case "up", "down":
		if m.transfer {
			i := m.peerRow()
			if len(m.tree) > 0 {
				m.deviceID = m.tree[max(0, min(len(m.tree)-1, i+step(key)))].ID
			}
		} else {
			m.row = max(0, min(len(m.filtered)-1, m.row+step(key)))
		}
	case "left", "right":
		if m.transfer && m.detail {
			m.zoomOffset = max(0, min(chunks(m.job())-32, m.zoomOffset+32*step(key)))
			break
		}
		if !m.transfer && !m.detail {
			n := len(catalog.Categories)
			m.category = (m.category + step(key) + n) % n
			m.filter("")
		}
	case "enter":
		if m.transfer && m.layout != transferView {
			m.layout = transferView
		} else if m.transfer || len(m.filtered) > 0 {
			m.detail = !m.detail
			if m.detail && m.transfer && len(m.tree) > 0 {
				m.zoomOffset = max(0, min(chunks(m.job())-32, int(m.tree[m.peerRow()].Bytes/dm.ChunkSize)-16))
			}
		}
	case " ":
		if !m.transfer && len(m.filtered) > 0 {
			id := m.selection().ID()
			m.marked[id] = !m.marked[id]
		}
	case "o":
		if !m.transfer {
			selected := m.selection().ID()
			m.order = (m.order + 1) % 3
			m.results = catalog.Merge(m.results, m.order)
			m.filter(selected)
		}
	case "d", "D":
		if !m.transfer {
			return m.queue(key == "D")
		}
	case "p", "r", "c", "a", "x", "m":
		if m.transfer {
			return m.jobAction(key, m.job())
		}
	}
	return nil
}

func (m *model) openSources() {
	m.draftSFW = m.settings.SFWOnly
	m.disabled = maps.Clone(m.settings.Disabled)
	if m.disabled == nil {
		m.disabled = map[string]bool{}
	}
}

func (m *model) sourceKey(key string) tea.Cmd {
	switch key {
	case "up", "down":
		m.sourceRow = max(0, min(len(m.settings.Providers)-1, m.sourceRow+step(key)))
	case " ":
		name := m.settings.Providers[m.sourceRow].Name
		m.disabled[name] = !m.disabled[name]
	case "a":
		m.disabled = map[string]bool{}
	case "f":
		m.draftSFW = !m.draftSFW
	case "enter":
		// An omitted entry and an explicit false both mean enabled.
		// Keep the current search and marked results if nothing changed.
		if m.draftSFW == m.settings.SFWOnly && !slices.ContainsFunc(m.settings.Providers, func(p catalog.Provider) bool {
			return m.disabled[p.Name] != m.settings.Disabled[p.Name]
		}) {
			m.disabled = nil
			return nil
		}
		if err := m.settings.Apply(m.disabled, m.draftSFW); err != nil {
			m.notice = err.Error()
			return nil
		}
		m.disabled = nil
		if m.submitted {
			return m.beginSearch()
		}
	case "esc", "s":
		m.disabled = nil
	}
	return nil
}
