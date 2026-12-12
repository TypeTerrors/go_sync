package cascade

import (
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/sessionmodel"
	tea "github.com/charmbracelet/bubbletea"
	lip "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func pressMenuKey(t *testing.T, m *model, keys ...tea.KeyType) tea.Cmd {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		updated, c := m.Update(tea.KeyMsg{Type: k})
		*m, cmd = updated.(model), c
		if view := m.View(); lip.Width(view) != m.width || lip.Height(view) != m.height {
			t.Fatalf("menu overflowed at %dx%d\n%s", m.width, m.height, view)
		}
	}
	return cmd
}

func TestMenuWithOnlyArrows(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}, {140, 40}} {
		m := reference(t)
		m.width, m.height = size[0], size[1]
		m.input.Focus()
		m.input.SetValue("episode 3")
		m.host.PID, m.host.LAN = 901, "open"
		m.snap.LAN = "open"
		m.host.Downloads.Device = m.snap.Device
		pressMenuKey(t, &m, tea.KeyF2, tea.KeyDown, tea.KeyEnter)
		if m.showFolders || m.page != pageTour || !strings.Contains(m.View(), "One computer is enough") {
			t.Fatal("downloads-only menu should offer the quick tour")
		}
		pressMenuKey(t, &m, tea.KeyEsc, tea.KeyF2, tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyEnter)
		view := ansi.Strip(m.View())
		for _, label := range []string{"› Receiving", "Destinations", "Search sources", "Connection details", "Open LAN", "Enter Open"} {
			if !strings.Contains(view, label) {
				t.Fatalf("missing %q\n%s", label, view)
			}
		}
		for _, noise := range []string{"--network", "gosync trust", "PID", "TLS", "Device ID"} {
			if strings.Contains(view, noise) {
				t.Fatalf("unexpected %q\n%s", noise, view)
			}
		}
		pressMenuKey(t, &m, tea.KeyUp, tea.KeyEnter)
		if !strings.Contains(m.View(), "PID 901") || !strings.Contains(m.View(), "Mutual TLS") {
			t.Fatal(m.View())
		}
		pressMenuKey(t, &m, tea.KeyEsc, tea.KeyUp, tea.KeyEnter)
		if m.page != pageSources || !strings.Contains(m.View(), "YTS") {
			t.Fatal(m.View())
		}
		pressMenuKey(t, &m, tea.KeyEnter)
		if m.page != pageSettings || m.disabled != nil || m.settingsRow != settingSources {
			t.Fatal("did not return to Sources")
		}
		pressMenuKey(t, &m, tea.KeyEsc)
		if m.showFolders || !m.input.Focused() || m.input.Value() != "episode 3" {
			t.Fatal("lost the draft")
		}
		pressMenuKey(t, &m, tea.KeyF2, tea.KeyUp, tea.KeyEnter)
		if !m.help || !strings.Contains(m.View(), "GoSync downloads") {
			t.Fatal("menu help unavailable")
		}
		pressMenuKey(t, &m, tea.KeyEsc, tea.KeyTab, tea.KeyTab)
		if m.help || m.transfer || !m.input.Focused() || m.input.Value() != "episode 3" {
			t.Fatal("Tab or Help lost the draft")
		}
	}
}

func TestSettingsIdentifyTheActiveProfile(t *testing.T) {
	m := reference(t)
	m.host.PID = 123
	m.host.Permanent = &sessionmodel.PermanentStatus{}
	if m.connectionLabel() != "Invitation group" {
		t.Fatal("an unconfigured folder was reported as a workspace")
	}
	m.host.Permanent.Configured = true
	if m.connectionLabel() != "Sync workspace" {
		t.Fatal("a paused workspace lost its identity")
	}
	m.host.LocalOnly = true
	m.host.Discovery = true
	m.page = pageConnection
	if text := ansi.Strip(m.View()); !strings.Contains(text, "Local downloads only") || strings.Contains(text, "mDNS") {
		t.Fatal("local downloads should never claim to advertise on the network")
	}
}

func TestMenuActionsStayBoundToTheirOriginalSelection(t *testing.T) {
	m := reference(t)
	m.width, m.height = 72, 20
	c := &testClient{}
	m.client = c
	openFirst := func() {
		pressMenuKey(t, &m, tea.KeyF2, tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyDown)
	}
	openFirst()
	if !strings.Contains(m.View(), "Download selection") {
		t.Fatal(m.View())
	}
	m.row++
	if pressMenuKey(t, &m, tea.KeyEnter) != nil || m.busy || !strings.Contains(m.notice, "Selection changed") {
		t.Fatal("started a different download")
	}
	openFirst()
	cmd := pressMenuKey(t, &m, tea.KeyEnter)
	if cmd == nil || cmd().(actionMsg).err != nil || len(c.requests) != 1 || c.requests[0].Source != m.selection().Link {
		t.Fatal("menu didn't start the chosen download")
	}
	m.busy = false
	m.key("3")
	openFirst()
	pressMenuKey(t, &m, tea.KeyDown)
	if !strings.Contains(m.View(), "Pause download") {
		t.Fatal(m.View())
	}
	m.snap.Jobs[0].State = dm.Paused
	if pressMenuKey(t, &m, tea.KeyEnter) != nil || m.busy {
		t.Fatal("stale Pause command resumed a download")
	}
}

func TestSettingsDoNotConsumePendingConfirmation(t *testing.T) {
	m := reference(t)
	m.key("3")
	m.key("c")
	req := m.confirm
	pressMenuKey(t, &m, tea.KeyF2)
	if len(m.actions) > 0 {
		t.Fatal("actions offered during confirmation")
	}
	for _, key := range []rune{'4', 's'} {
		receivingStep(&m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
	}
	if m.page != pageSources {
		t.Fatal("settings key was swallowed")
	}
	pressMenuKey(t, &m, tea.KeyEsc, tea.KeyEsc)
	if req == nil || m.confirm != req || m.page != pageMain || !strings.Contains(m.View(), "Cancel the local download") {
		t.Fatal("confirmation lost when leaving settings")
	}
}

func TestPeersOfferOnlyAvailableActions(t *testing.T) {
	m := reference(t)
	m.page = pagePeers
	m.snap.Peers = append([]dm.Peer{{ID: "none", Name: "No job", Online: true}}, m.snap.Peers...)
	if strings.Contains(m.View(), "Inspect copy") {
		t.Fatal("unavailable action")
	}
	pressMenuKey(t, &m, tea.KeyDown)
	if !strings.Contains(m.View(), "Inspect copy") {
		t.Fatal(m.View())
	}
	pressMenuKey(t, &m, tea.KeyEnter)
	if m.page != pageMain || !m.transfer || m.deviceID != "Studio" {
		t.Fatal("failed to open copy")
	}
}
