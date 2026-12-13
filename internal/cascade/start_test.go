package cascade

import (
	"context"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func startModel(t *testing.T) model {
	t.Helper()
	settings, err := catalog.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(context.Background(), nil, settings, nil)
	m.refresh(dm.Snapshot{Device: dm.Peer{ID: "local", Name: "Laptop", Mode: "off"}, Role: peerprofile.Interactive, LAN: "open", Folder: "/home/test/Downloads"})
	return m
}

type localHostClient struct{ testClient }

func (*localHostClient) Activity(context.Context) (control.Activity, error) {
	return control.Activity{PID: 42, LocalOnly: true}, nil
}

func TestFirstScreenUsesLocalPolicyBeforeOpeningSettings(t *testing.T) {
	m := startModel(t)
	m.client = &localHostClient{}
	m.snap.LAN = ""
	for _, cmd := range m.Init()().(tea.BatchMsg) {
		if msg, ok := cmd().(hostMessage); ok {
			next, _ := m.Update(msg)
			m = next.(model)
		}
	}
	for _, width := range []int{72, 96} {
		m.width, m.height = width, 24
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "Local downloads only") || strings.Contains(view, "Send only") || strings.Contains(view, "No receivers") {
			t.Fatal(view)
		}
	}
	next, _ := m.Update(hostMessage{err: control.ErrUnavailable})
	if !next.(model).host.LocalOnly {
		t.Fatal("transient refresh failure lost the local policy")
	}
	m.host = control.Activity{PID: 42, LAN: "named", LANInterface: "mirror0", LANAddress: "10.71.0.1", Discovery: true}
	m.snap.LAN, m.page = "named", pageConnection
	if view := ansi.Strip(m.View()); !strings.Contains(view, "mirror0 · 10.71.0.1") {
		t.Fatal(view)
	}
}

func TestOptionalTourPreservesSearch(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}, {138, 46}} {
		m := startModel(t)
		m.width, m.height = size[0], size[1]
		check := func(want ...string) {
			t.Helper()
			screen := ansi.Strip(m.View())
			for _, s := range want {
				if !strings.Contains(screen, s) {
					t.Fatalf("missing %q at %v\n%s", s, size, screen)
				}
			}
		}
		check("F1 Quick tour", "Ctrl+P Peers", "Download here", "No receivers yet", "gosync --service", "Open LAN")
		if !m.input.Focused() || m.page != pageMain {
			t.Fatal("the tour blocked the first download")
		}
		m.input.SetValue("draft 3")
		pressMenuKey(t, &m, tea.KeyF1, tea.KeyLeft)
		check("1 of 4", "Origin", "One computer is enough")
		pressMenuKey(t, &m, tea.KeyRight)
		check("2 of 4", "gosync --service", "NAS", "Desktop", "Stores and relays", "Safe to disconnect")
		pressMenuKey(t, &m, tea.KeyDown, tea.KeyRight)
		check("4 of 4", "gosync backup", "gosync recover", "Enter Done")
		m.tourKey("1")
		check("1 of 4", "Sync a project")
		m.tourKey("3")
		check("3 of 4", ".gosyncignore", "deletions travel both ways")
		m.tourKey("4")
		pressMenuKey(t, &m, tea.KeyUp, tea.KeyEnter, tea.KeyEnter)
		if !m.input.Focused() || m.input.Value() != "draft 3" || m.page != pageMain || m.busy || m.submitted {
			t.Fatal("tour changed the draft or started work")
		}
		pressMenuKey(t, &m, tea.KeyF2)
		if strings.Contains(m.View(), "Folder Transfers") || strings.Contains(m.View(), "Choose receivers") {
			t.Fatal("advertised unavailable actions")
		}
		pressMenuKey(t, &m, tea.KeyDown, tea.KeyEnter, tea.KeyEnter)
		check("2 of 4")
		pressMenuKey(t, &m, tea.KeyCtrlP)
		check("No peers yet")
		pressMenuKey(t, &m, tea.KeyEsc)
		if m.page != pageMain || m.input.Value() != "draft 3" {
			t.Fatal("lost draft")
		}
	}
}

func TestStartReportsRealRoleAndDiscovery(t *testing.T) {
	m := startModel(t)
	other := dm.Peer{ID: "remote", Name: "Media", Mode: "automatic", Role: peerprofile.Service, Online: true}
	m.snap.Peers = []dm.Peer{other}
	expect := func(want string) {
		t.Helper()
		if view := ansi.Strip(m.View()); !strings.Contains(view, want) {
			t.Fatalf("expected %q\n%s", want, view)
		}
	}
	expect("Automatic copies  →  Media")
	m.snap.Peers[0].Mode = "manual"
	expect("Approval required")
	m.snap.Peers[0].Mode = "off"
	expect("No receivers yet")
	m.snap.Peers[0] = other
	m.snap.Peers[0].Online = false
	expect("No receivers yet")
	m.snap.Peers[0] = other
	m.snap.Peers[0].Role = peerprofile.Interactive
	expect("No receivers yet")
	m.snap.LAN = "named"
	expect("same private phrase")
	pressMenuKey(t, &m, tea.KeyF1, tea.KeyEnter)
	expect("gosync --service --network -")
	pressMenuKey(t, &m, tea.KeyEsc)
	m.host.LocalOnly = true
	m.snap.LAN = ""
	expect("Local downloads only")
	m.host.LocalOnly = false
	m.snap.Role = peerprofile.Service
	m.snap.Device.Mode = "automatic"
	expect("Ready to receive")
	expect("Closing this terminal leaves the service running.")
	m.snap.Device.Mode = "manual"
	expect("Ask before receiving")
	m.snap.Device.Mode = "off"
	expect("Receiving is off")
	m.connectionError = "Reconnecting"
	expect("Checking this device")
}

func TestTourDoesNotStealConfirmationOrHiddenSearch(t *testing.T) {
	m := reference(t)
	m.key("3")
	m.key("c")
	pending := m.confirm
	pressMenuKey(t, &m, tea.KeyF2, tea.KeyF1, tea.KeyEsc)
	if m.confirm != pending || pending == nil || m.page != pageMain {
		t.Fatal("lost pending confirmation")
	}
	m.key("esc")
	pressMenuKey(t, &m, tea.KeyF2, tea.KeyF1)
	if m.page != pageTour {
		t.Fatal("F1 from a folder-capable menu")
	}
	pressMenuKey(t, &m, tea.KeyEsc)
	if !m.transfer || !strings.Contains(ansi.Strip(m.View()), "Origin") {
		t.Fatal("lost the transfer inspector")
	}
}
