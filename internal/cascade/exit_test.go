package cascade

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
	lip "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type exitClient struct {
	testClient
	report dm.ExitReport
	err    error
	checks int
}

func (c *exitClient) CheckExit(ctx context.Context) (dm.ExitReport, error) {
	c.checks++
	return c.report, c.err
}

func applyExit(t *testing.T, m *model, cmd tea.Cmd) tea.Cmd {
	t.Helper()
	if cmd == nil {
		t.Fatal("missing command")
	}
	next, out := m.Update(cmd())
	*m = next.(model)
	return out
}

func expectQuit(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("did not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected QuitMsg")
	}
}

func TestLastTerminalExit(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}, {140, 40}} {
		m := reference(t)
		m.width, m.height = size[0], size[1]
		m.snap.Role = peerprofile.Interactive
		c := &exitClient{report: dm.ExitReport{Unfinished: 1, Unconfirmed: 2}}
		m.client = c
		stale := pressMenuKey(t, &m, tea.KeyCtrlC)
		if c.checks != 0 || !strings.Contains(m.View(), "Checking delivery") {
			t.Fatal("blocking check")
		}
		pressMenuKey(t, &m, tea.KeyEsc)
		if applyExit(t, &m, stale) != nil || m.exit != nil {
			t.Fatal("canceled check resurfaced")
		}
		if applyExit(t, &m, pressMenuKey(t, &m, tea.KeyCtrlC)) != nil || m.exit.quit {
			t.Fatal("warning bypassed")
		}
		for _, s := range []string{"1 unfinished", "2 without a confirmed", "Keep running", "Quit and resume later", "Other peers may need it"} {
			if !strings.Contains(ansi.Strip(m.View()), s) {
				t.Errorf("missing %q at %v", s, size)
			}
		}
		if pressMenuKey(t, &m, tea.KeyEnter) != nil || m.exit != nil {
			t.Fatal("default did not keep running")
		}
		c.err = errors.New("unreachable")
		applyExit(t, &m, pressMenuKey(t, &m, tea.KeyCtrlC))
		if !strings.Contains(m.View(), "could not check") {
			t.Fatal("failure bypassed warning")
		}
		expectQuit(t, pressMenuKey(t, &m, tea.KeyDown, tea.KeyEnter))
		pressMenuKey(t, &m, tea.KeyEsc)
		c.err, c.report = nil, dm.ExitReport{Local: 1, Delivered: 1}
		expectQuit(t, applyExit(t, &m, pressMenuKey(t, &m, tea.KeyCtrlC)))
		m.exit = nil
		m.snap.Role = peerprofile.Service
		expectQuit(t, pressMenuKey(t, &m, tea.KeyCtrlC))
		if c.checks != 4 {
			t.Fatalf("service exit requested proof: %d", c.checks)
		}
	}
}

func TestDeliveryAdviceUsesWholeBatch(t *testing.T) {
	m := reference(t)
	m.snap.Role = peerprofile.Interactive
	j := &m.snap.Jobs[0]
	j.State = dm.Complete
	if !strings.Contains(m.deliveryLine(*j, 72), "Local only") || m.safeToDisconnect() {
		t.Fatal("solo job")
	}
	j.Delivery = dm.Delivery{Shared: true, Pending: 1, Offline: 2}
	if m.safeToDisconnect() || !strings.Contains(m.deliveryLine(*j, 72), "unconfirmed") {
		t.Fatal("unverified job")
	}
	j.Delivery.Holders = []string{"Studio"}
	if !m.safeToDisconnect() {
		t.Fatal("verified job")
	}
	for _, s := range []string{"Safe to disconnect", "Verified on Studio", "1 pending", "2 offline"} {
		if !strings.Contains(ansi.Strip(m.deliveryLine(*j, 96)), s) {
			t.Errorf("missing %q", s)
		}
	}
	j.Progress[1].Name = strings.Repeat("海", 40)
	for _, w := range []int{70, 72, 80, 96} {
		if line := m.deliveryLine(*j, w); lip.Width(line) > w || !strings.Contains(line, "Safe to disconnect") || !strings.Contains(line, "offline") {
			t.Fatalf("bad width %d: %q", w, line)
		}
	}
	m.snap.Jobs = append(m.snap.Jobs, dm.Job{ID: "second", State: dm.Running, Summary: true})
	if m.safeToDisconnect() {
		t.Fatal("another job is running")
	}
	other := &m.snap.Jobs[1]
	other.State, other.Delivery.Shared = dm.Complete, true
	if m.safeToDisconnect() {
		t.Fatal("other job unconfirmed")
	}
	other.History = true
	if !m.safeToDisconnect() {
		t.Fatal("past session counted")
	}
	m.connectionError = "lost connection"
	if m.safeToDisconnect() {
		t.Fatal("stale snapshot")
	}
}

func TestRoleControls(t *testing.T) {
	m := reference(t)
	m.snap.Role = peerprofile.Interactive
	m.refresh(m.snap)
	m.page = pageSettings
	if view := ansi.Strip(m.View()); strings.Contains(view, "Receiving") || strings.Contains(view, "Destinations") {
		t.Fatal(view)
	}
	pressMenuKey(t, &m, tea.KeyUp)
	if m.settingsRow != settingConnection {
		t.Fatal("hidden setting is selectable")
	}
	m.settingsRow = settingReceiving
	if m.openSetting() != nil || m.page != pageSettings {
		t.Fatal("edited hidden setting")
	}
	m.page = pageMain
	m.key("?")
	if view := ansi.Strip(m.View()); strings.Contains(view, "Accept") || !strings.Contains(view, "Retry download or delivery") {
		t.Fatal(view)
	}
	m.key("esc")
	m.width, m.height = 96, 28
	m.snap.Role = peerprofile.Service
	m.snap.LAN = "open"
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Connected to service") || m.exitLabel() != "Detach" {
		t.Fatal(view)
	}
	m.queuedUntil, m.notice = time.Now().Add(-time.Second), "Queued 1"
	next, _ := m.Update(snapshotMsg{snapshot: m.snap})
	if next.(model).notice != "" {
		t.Fatal("stale queue notice")
	}
}

func TestRemovedTransferRowHasSeparateColumns(t *testing.T) {
	m := reference(t)
	m.tree = []node{{Progress: dm.Progress{Peer: dm.Peer{ID: "local", Name: "Laptop", Online: true}, State: dm.Removed}}}
	for _, w := range []int{72, 80, 96} {
		lines := make([]string, 1)
		m.routes(lines, w, false)
		text := ansi.Strip(lines[0])
		if !strings.HasSuffix(text, "—       removed") || lip.Width(text) > w {
			t.Fatalf("columns at %d: %q", w, text)
		}
	}
}
