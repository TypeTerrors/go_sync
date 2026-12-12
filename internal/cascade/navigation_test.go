package cascade

import (
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
	lip "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestArrivalLeavesSearchAndInspectionAlone(t *testing.T) {
	m := reference(t)
	m.input.Focus()
	m.input.SetValue("unsubmitted")
	m.snap.Jobs[0].State = dm.Complete
	original := m.jobID
	s := m.snap
	s.Jobs = append([]dm.Job{{ID: "offered", Name: "Test", State: dm.Offered, Origin: "remote"}}, s.Jobs...)
	m.refresh(s)
	if m.jobID != original || !m.input.Focused() || m.input.Value() != "unsubmitted" || !strings.Contains(ansi.Strip(m.View()), "Needs approval") {
		t.Fatal("offer interrupted search", m.View())
	}
	m.input.Blur()
	m.refresh(s)
	if m.jobID != original {
		t.Fatal("selection changed on a repeat snapshot")
	}
}

func TestNavigationFitsAndKeepsSelection(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}, {132, 35}} {
		m := reference(t)
		m.width, m.height = size[0], size[1]
		m.row = 3
		m.marked[m.selection().ID()] = true
		m.deviceID = "Studio"
		m.input.Focus()
		for _, key := range []tea.KeyMsg{{Type: tea.KeyF2}, {Type: tea.KeyRunes, Runes: []rune{'3'}}, {Type: tea.KeyDown}, {Type: tea.KeyF2}, {Type: tea.KeyRunes, Runes: []rune{'4'}}, {Type: tea.KeyEsc}} {
			updated, _ := m.Update(key)
			m = updated.(model)
			if view := m.View(); lip.Width(view) != m.width || lip.Height(view) != m.height {
				t.Fatalf("unexpected size for %v\n%s", size, view)
			}
		}
		if m.page != pageMain || !m.input.Focused() || !m.marked[m.selection().ID()] || m.deviceID != "Studio" || m.row != 3 {
			t.Fatal("lost selection")
		}
	}
}

func TestReceivingFitsAndKeepsFrozenSenderIdentity(t *testing.T) {
	m := reference(t)
	m.page = pageReceiving
	m.receiving.book = dm.DestinationBook{Device: m.snap.Device, Default: dm.Destination{Label: "Default inbox", Available: true}}
	for i := 0; i < 30; i++ {
		id := strings.Repeat(string(rune('a'+i)), 32)
		m.receiving.book.Entries = append(m.receiving.book.Entries, dm.Destination{ID: id, Label: strings.Repeat("長", 36), Path: strings.Repeat("/例", 45), Available: true})
		m.receiving.selected = id
	}
	m.snap.Peers = []dm.Peer{{ID: "real", Name: "Atlas", Online: true}}
	m.receiveUpdate(tea.KeyMsg{Type: tea.KeyEnter})
	m.snap.Peers[0].ID = "other"
	if m.receiving.form != "senders" || m.receiving.senders[0].ID != "real" {
		t.Fatal("peer row shifted during permission edit")
	}
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}} {
		m.width, m.height = size[0], size[1]
		for _, form := range []string{"senders", "mode", "remove", "add", "rename", ""} {
			m.receiving.form = form
			if form == "rename" || form == "add" {
				m.receiving.labelInput(form, "Media")
			}
			if s := m.View(); lip.Width(s) != m.width || lip.Height(s) != m.height {
				t.Fatalf("wrong size %v %s\n%s", size, form, s)
			}
		}
	}
}
