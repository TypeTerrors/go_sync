package cascade

import (
	"context"
	"fmt"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type setup struct {
	choices []string
	row     int
	prompt  *textinput.Model
	done    bool
	width   int
}

func (setup) Init() tea.Cmd { return nil }
func (m setup) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch key := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(20, key.Width-8)
	case tea.KeyMsg:
		if key.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.prompt != nil {
			switch key.String() {
			case "esc":
				m.prompt = nil
				return m, nil
			case "enter":
				if strings.TrimSpace(m.prompt.Value()) != "" {
					m.done = true
					return m, tea.Quit
				}
			}
		} else {
			switch key.String() {
			case "esc", "q":
				return m, tea.Quit
			case "up", "k":
				m.row = max(0, m.row-1)
			case "down", "j":
				m.row = min(len(m.choices)-1, m.row+1)
			case "enter":
				if m.choices[m.row] == JoinGroup {
					t := textinput.New()
					t.Width = min(64, m.width-4)
					t.Prompt = "› "
					t.Placeholder = "Private invitation directory"
					m.prompt = &t
					return m, t.Focus()
				}
				m.done = true
				return m, tea.Quit
			}
		}
	}
	if m.prompt != nil {
		t, cmd := m.prompt.Update(msg)
		m.prompt = &t
		return m, cmd
	}
	return m, nil
}

const (
	LocalOnly   = "Use this computer only"
	CreateGroup = "Create a group"
	JoinGroup   = "Join a group"
)

func (m setup) View() string {
	accent := lipgloss.NewStyle().Foreground(lipgloss.Color("#72e0c5")).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color("#9ba9be"))
	hint := "Choose a profile. Existing transfers stay on their current peer."
	if m.choices[0] == LocalOnly {
		hint = "Download here or pair your devices. Folder sync is optional."
	}
	rows := []string{accent.Render("GoSync  /  This device"), "", hint, ""}
	for i, label := range m.choices {
		if i == m.row {
			rows = append(rows, accent.Render("› "+catalog.Clean(label)))
		} else {
			rows = append(rows, "  "+catalog.Clean(label))
		}
	}
	rows = append(rows, "")
	if m.prompt != nil {
		rows = append(rows, "Paste the directory received from the group owner.", m.prompt.View(), "")
	}
	rows = append(rows, muted.Render("↑↓  choose     Enter  continue     Esc  back"))
	return lipgloss.NewStyle().Width(m.width).Margin(2, 4).Render(strings.Join(rows, "\n"))
}

// Setup returns the selected index and an optional local invitation path.
func Setup(ctx context.Context, choices []string) (int, string, error) {
	if len(choices) == 0 {
		return 0, "", fmt.Errorf("no setup choices")
	}
	// The CLI already handles SIGINT and SIGTERM through ctx. A second
	// signal handler can try to send a message after the event loop exits.
	result, err := tea.NewProgram(setup{choices: choices, width: 76},
		tea.WithAltScreen(), tea.WithoutSignalHandler(), tea.WithContext(ctx)).Run()
	if err != nil {
		return 0, "", err
	}
	s := result.(setup)
	if !s.done {
		return 0, "", context.Canceled
	}
	if s.prompt != nil {
		return s.row, strings.TrimSpace(s.prompt.Value()), nil
	}
	return s.row, "", nil
}
