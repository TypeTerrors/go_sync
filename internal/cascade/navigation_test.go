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
