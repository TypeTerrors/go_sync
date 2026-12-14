package cascade

import (
	"context"
	"errors"
	"fmt"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
)

type exitPrompt struct {
	checking     bool
	cancel       context.CancelFunc
	report       dm.ExitReport
	failed, quit bool
}

type exitResult struct {
	prompt *exitPrompt
	report dm.ExitReport
	err    error
}

type folderExit struct{}

func (m model) interactive() bool { return m.snap.Role == peerprofile.Interactive }

func (m model) exitLabel() string {
	if m.interactive() && m.snap.Terminals < 2 {
		return "Quit"
	}
	return "Detach"
}

func (m *model) requestExit() tea.Cmd {
	if m.snap.Role == peerprofile.Service {
		return tea.Quit
	}
	client, ok := m.client.(interface {
		CheckExit(context.Context) (dm.ExitReport, error)
	})
	if !ok && !m.interactive() {
		return tea.Quit
	}
	// Existing pre-role hosts survive detach. No new actions can be started
	// while we wait for fresh confirmation from a temporary host.
	if m.snap.Role == "" && m.snap.Device.ID != "" {
		return tea.Quit
	}
	ctx, cancel := context.WithTimeout(m.ctx, 12*time.Second)
	p := &exitPrompt{checking: true, cancel: cancel}
	m.exit = p
	busy := m.busy
	return func() tea.Msg {
		defer cancel()
		if busy || !ok {
			return exitResult{prompt: p, err: errors.New("pending work")}
		}
		report, err := client.CheckExit(ctx)
		return exitResult{p, report, err}
	}
}

func (m *model) exitKey(key string) tea.Cmd {
	p := m.exit
	if key == "esc" {
		p.cancel()
		m.exit, m.switchTo = nil, nil
		return nil
	}
	if p.checking {
		return nil
	}
	switch key {
	case "up", "down", "tab", "shift+tab":
		p.quit = !p.quit
	case "enter":
		if p.quit {
			return tea.Quit
		}
		m.exit, m.switchTo = nil, nil
	case "q":
		if m.width < 72 || m.height < 20 {
			return tea.Quit
		}
	}
	return nil
}

func (m model) exitView() string {
	p := m.exit
	if m.width < 72 || m.height < 20 {
		message := "Work may pause · q Quit · Esc Stay"
		if p.checking {
			message = "Checking delivery · Esc Stay"
		}
		return clean(message, max(1, m.width))
	}
	l := make([]string, m.height)
	l[0] = m.header(false)
	l[1], l[m.height-2] = rule(m.width), rule(m.width)
	y := max(3, (m.height-12)/2)
	if p.checking {
		l[y] = hot("  Checking delivery…")
		l[y+2] = dim("  Waiting for a service to confirm its saved copy.")
		l[m.height-1] = hints("Esc", "Keep running")
		return canvas(l, m.width)
	}
	l[y] = hot("  Close this temporary peer?")
	switch {
	case p.failed:
		l[y+2] = "  GoSync could not check every transfer."
	case p.report.Unconfirmed > 0 && p.report.Unfinished > 0:
		l[y+2] = fmt.Sprintf("  %d unfinished · %d without a confirmed service copy", p.report.Unfinished, p.report.Unconfirmed)
	case p.report.Unconfirmed > 0:
		l[y+2] = "  Waiting for a verified service copy of " + quantity(p.report.Unconfirmed, "download") + "."
	default:
		l[y+2] = "  Still working on " + quantity(p.report.Unfinished, "download") + "."
	}
	l[y+3] = dim("  Quitting stops this sender. Other peers may need it to finish.")
	l[y+4] = dim("  Your local files and saved progress will stay on this device.")
	l[y+6] = selectLine("  Keep running", !p.quit, m.width)
	l[y+7] = selectLine("  Quit and resume later", p.quit, m.width)
	l[y+9] = dim("  Reopen GoSync and use Transfers to resume or retry delivery.")
	if m.switchTo != nil {
		l[y+7] = selectLine("  Pause here and switch to "+m.switchTo.Preset, p.quit, m.width)
		l[y+9] = dim("  Keep running cancels the switch and keeps your default.")
	}
	l[m.height-1] = hints("↑↓", "Choose", "Enter", "Select", "Esc", "Keep running")
	return canvas(l, m.width)
}
