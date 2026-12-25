package cascade

import (
	"slices"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
)

// Keep an open editor or confirmation intact when the user visits the menu.
func (m model) downloadOverlay() bool {
	return m.confirm != nil || m.history || m.picker != nil || m.disabled != nil ||
		m.options != nil || m.review != nil || m.selectPeers || m.help || m.files
}

type menuAction struct {
	title, key, hint, target string
}

// Capture the rows when the menu opens. A transfer finishing or a new search
// result arriving must never put another action under the user's cursor.
func (m model) downloadActions() []menuAction {
	if m.showFolders || m.downloadOverlay() {
		return nil
	}
	var rows []menuAction
	add := func(title, shortcut, target string) {
		hint := shortcut
		switch shortcut {
		case "ctrl+o":
			hint = "Ctrl+O"
		case "f1":
			hint = "F1"
		}
		rows = append(rows, menuAction{title, shortcut, hint, target})
	}
	if m.transfer {
		j := m.job()
		if j.ID != "" {
			add("View files", "f", j.ID)
			switch j.State {
			case dm.Complete:
				if j.CanResend {
					add("Retry delivery", "r", j.ID)
				}
			case dm.Offered:
				add("Accept in inbox", "a", j.ID)
				add("Choose a folder", "m", j.ID)
			case dm.Paused:
				if j.ReviewZIP {
					add("Review ZIP", "p", j.ID)
				} else {
					add("Resume download", "p", j.ID)
				}
			case dm.Failed, dm.NeedsFolder:
				add("Retry download", "r", j.ID)
			case dm.NeedsDestination:
				add("Review destinations", "u", j.ID)
			default:
				if dm.Active(j.State) {
					add("Pause download", "p", j.ID)
				}
			}
		}
	} else {
		if id := m.selection().ID(); id != "" && !m.input.Focused() {
			add("Download selection", "d", id)
			add("Download to a folder…", "D", id)
		} else {
			add("Open a local file…", "ctrl+o", "")
		}
		if len(m.snap.Peers) > 0 || len(m.targets) > 0 || len(m.snap.Preferences) > 0 {
			add("Choose receivers", "u", "")
		}
	}
	if len(m.snap.Jobs) > 0 {
		add("All downloads", "j", "")
	}
	if !m.downloadsOnly() {
		add("Quick tour", "f1", "")
	}
	add("Keyboard shortcuts", "?", "")
	return rows
}

func (m *model) runMenuAction(action menuAction) tea.Cmd {
	m.page = pageMain
	if !slices.Contains(m.downloadActions(), action) {
		m.notice = "Selection changed. Open the menu again."
		return nil
	}
	return m.key(action.key)
}
