package cascade

import (
	"context"
	"fmt"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// A legacy installation can contain multiple unselected profiles. Picking
// one never creates a new identity or goes through the setup wizard.
type chooser struct {
	choices    []string
	row, width int
	done       bool
}

func (chooser) Init() tea.Cmd { return nil }
func (m chooser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch key := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(20, key.Width-8)
	case tea.KeyMsg:
		switch key.String() {
		case "ctrl+c", "esc", "q":
			return m, tea.Quit
		case "up", "k":
			m.row = max(0, m.row-1)
		case "down", "j":
			m.row = min(len(m.choices)-1, m.row+1)
		case "enter":
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}
func (m chooser) View() string {
	rows := []string{strong(mint, "GoSync  /  This device"), "", "Choose a profile. Existing transfers stay on their current peer.", ""}
	for i, choice := range m.choices {
		if i == m.row {
			rows = append(rows, strong(mint, "› "+catalog.Clean(choice)))
		} else {
			rows = append(rows, "  "+catalog.Clean(choice))
		}
	}
	rows = append(rows, "", dim("↑↓  choose     Enter  continue     Esc  back"))
	return lipgloss.NewStyle().Width(m.width).Margin(2, 4).Render(strings.Join(rows, "\n"))
}
func ChooseProfile(ctx context.Context, choices []string) (int, error) {
	if len(choices) == 0 {
		return 0, fmt.Errorf("no setup choices")
	}
	result, err := tea.NewProgram(chooser{choices: choices, width: 76}, tea.WithAltScreen(), tea.WithoutSignalHandler(), tea.WithContext(ctx)).Run()
	if err != nil {
		return 0, err
	}
	s := result.(chooser)
	if !s.done {
		return 0, context.Canceled
	}
	return s.row, nil
}
