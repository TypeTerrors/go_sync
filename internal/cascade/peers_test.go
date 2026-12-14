package cascade

import (
	"context"
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type folderPreferenceClient struct {
	testClient
	last dm.DestinationRequest
}

func (c *folderPreferenceClient) Destinations(_ context.Context, r dm.DestinationRequest) (dm.DestinationBook, error) {
	c.last = r
	switch r.Action {
	case "list":
		return dm.DestinationBook{Entries: []dm.Destination{
			{Label: "Movies", ID: "movies", Revision: 3, Available: true, Path: "/private/volume"},
			{Label: "TV Shows", ID: "tv", Revision: 8},
		}}, nil
	case "remember":
		return dm.DestinationBook{Preferences: map[string]dm.Choice{
			r.Peer: {ID: r.ID, Revision: r.Revision, Label: "Movies"},
		}}, nil
	}
	return dm.DestinationBook{}, nil
}

func TestPeerFolderBeforeDownload(t *testing.T) {
	for _, wh := range [][2]int{{72, 20}, {80, 24}, {96, 28}} {
		m := reference(t)
		c := &folderPreferenceClient{}
		m.width, m.height, m.client = wh[0], wh[1], c
		one := dm.Peer{ID: "first", Name: "Plex", Role: peerprofile.Service, Mode: "automatic", Online: true, Destinations: true}
		two := one
		two.ID = "other"
		m.refresh(dm.Snapshot{Device: m.snap.Device, Role: peerprofile.Interactive, LAN: "open", Peers: []dm.Peer{one, two}})
		m.input.Focus()
		m.input.SetValue("unfinished search")
		pressMenuKey(t, &m, tea.KeyCtrlP)
		if view := ansi.Strip(m.View()); !strings.Contains(view, "Future downloads") || !strings.Contains(view, "Enter Folder") {
			t.Fatal(view)
		}
		read := pressMenuKey(t, &m, tea.KeyEnter)
		if read == nil {
			t.Fatal("missing folder request")
		}
		// Discovery can reorder two machines with identical display names.
		m.snap.Peers = []dm.Peer{two, one}
		receivingStep(&m, read())
		if view := ansi.Strip(m.View()); c.last.Peer != one.ID || !strings.Contains(view, "Movies") || strings.Contains(view, "private") {
			t.Fatal(view, c.last)
		}
		if cmd := pressMenuKey(t, &m, tea.KeyDown, tea.KeyDown, tea.KeyEnter); cmd != nil || !strings.Contains(m.View(), "Location unavailable") {
			t.Fatal("saved an unavailable location")
		}
		save := pressMenuKey(t, &m, tea.KeyUp, tea.KeyEnter)
		if save == nil || pressMenuKey(t, &m, tea.KeyEnter) != nil {
			t.Fatal("expected exactly one save")
		}
		receivingStep(&m, save())
		if c.last.Action != "remember" || c.last.Peer != one.ID || c.last.ID != "movies" || c.last.Revision != 3 || c.last.Path != "" {
			t.Fatal(c.last)
		}
		if m.options != nil || m.page != pagePeers || m.inspectID != one.ID || !strings.Contains(m.View(), "Saved") {
			t.Fatal(m.View())
		}
		if len(m.targets)+len(m.choices)+len(c.requests) != 0 || m.preferred(one).Label != "Movies" {
			t.Fatal("default changed job scope or started a transfer")
		}
		m.snap.Peers = nil
		if cmd := pressMenuKey(t, &m, tea.KeyRight); cmd != nil || !strings.Contains(m.View(), "Offline") {
			t.Fatal("offline reset tried to query the peer")
		}
		receivingStep(&m, pressMenuKey(t, &m, tea.KeyEnter)())
		if c.last.Action != "reset" || c.last.Peer != one.ID || len(m.snap.Preferences) != 0 {
			t.Fatal(c.last)
		}
		pressMenuKey(t, &m, tea.KeyEsc)
		if !m.input.Focused() || m.input.Value() != "unfinished search" {
			t.Fatal("lost in-progress search")
		}
	}
}

func TestPeerFolderDoesNotReplaceAnotherAction(t *testing.T) {
	m := reference(t)
	m.page = pagePeers
	m.snap.Peers[0].Destinations = true
	cmd := pressMenuKey(t, &m, tea.KeyRight)
	if cmd == nil || !m.options.preference {
		t.Fatal("no folder action next to Inspect copy")
	}
	pressMenuKey(t, &m, tea.KeyEsc, tea.KeyDown)
	receivingStep(&m, cmd())
	if m.options != nil || m.page != pagePeers {
		t.Fatal("late response reopened the picker")
	}
	m.page = pageMain
	m.editTargets()
	m.targetKey("down")
	m.targetKey("right")
	first := m.options
	pressMenuKey(t, &m, tea.KeyF2, tea.KeyDown, tea.KeyDown, tea.KeyEnter)
	if first == nil || first.preference || m.page != pagePeers {
		t.Fatal("expected pending single-download chooser")
	}
	pressMenuKey(t, &m, tea.KeyRight, tea.KeyEnter, tea.KeyEsc)
	if m.options != first || m.page != pageMain || !m.selectPeers {
		t.Fatal("visiting peers changed the single-download choice")
	}
}

func TestPeerReceiversDoNotRerouteBlockedJob(t *testing.T) {
	m := reference(t)
	m.snap.Jobs[0].State = dm.NeedsDestination
	m.transfer, m.page = true, pagePeers
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if m.correct != "" || !m.selectPeers {
		t.Fatal("Peers selected the blocked transfer")
	}
	pressMenuKey(t, &m, tea.KeyDown, tea.KeySpace, tea.KeyEnter)
	if m.review != nil || len(m.targets) != 1 || !m.targets[m.snap.Peers[0].ID] {
		t.Fatal("next download selection did not stay separate")
	}
}

func TestYOLOSettingsHintRequiresLiveService(t *testing.T) {
	m := reference(t)
	m.page, m.snap.LAN, m.snap.Jobs = pagePeers, "yolo", nil
	for _, peer := range []dm.Peer{
		{ID: "offline", Role: peerprofile.Service, Mode: "automatic"},
		{ID: "relayed", Online: true, Role: peerprofile.Service},
		{ID: "temporary", Online: true, Role: peerprofile.Interactive, Mode: "off"},
		{ID: "available", Online: true, Role: peerprofile.Service, Mode: "off"},
	} {
		m.snap.Peers = []dm.Peer{peer}
		if strings.Contains(ansi.Strip(m.View()), "Press s to change") != (peer.ID == "available") {
			t.Fatal(peer.ID, m.View())
		}
	}
}

func TestPeersOnlyOfferSupportedFolders(t *testing.T) {
	m := reference(t)
	m.page = pagePeers
	m.snap.Jobs = nil
	for _, p := range []dm.Peer{
		{Mode: "automatic", Destinations: true},
		{Online: true, Mode: "automatic"},
		{Online: true, Mode: "off", Destinations: true},
		{Online: true, Mode: "automatic", Role: peerprofile.Interactive, Destinations: true},
		{Online: true, Destinations: true},
	} {
		p.ID = "peer"
		m.snap.Peers = []dm.Peer{p}
		pressMenuKey(t, &m, tea.KeyEnter, tea.KeyRight)
		if m.options != nil || strings.Contains(ansi.Strip(m.View()), "Enter Folder") {
			t.Fatal("offered a folder on an ineligible device", p)
		}
	}
	m.snap.Peers = nil
	m.snap.LAN = "named"
	if !strings.Contains(m.View(), "gosync --service --network -") {
		t.Fatal(m.View())
	}
	m.host.LocalOnly = true
	if strings.Contains(m.View(), "--service") {
		t.Fatal("local profile advertised remote setup")
	}
}
