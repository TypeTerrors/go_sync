package cascade

import (
	"context"
	"errors"
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type settingsClient struct {
	testClient
	seen    []dm.SettingsRequest
	failure error
}

func (c *settingsClient) PeerSettings(_ context.Context, q dm.SettingsRequest) (dm.PeerSettings, error) {
	c.seen = append(c.seen, q)
	out := dm.PeerSettings{
		Receiver: q.Peer, Revision: "before", Mode: "automatic", CanChangeMode: true,
		Inboxes: []dm.InboxOption{{ID: "lost", Label: "External", Available: false}, {ID: "work", Label: "Work", Available: true}},
	}
	if q.Edit != nil {
		out.Revision = "after"
		out.Mode = q.Edit.Value
	}
	return out, c.failure
}

func peerSettingRune(m *model, k string) tea.Cmd {
	return receivingStep(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
}

func TestPeerSettingsReviewIsBoundToIdentity(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}} {
		m := reference(t)
		c := &settingsClient{}
		m.client, m.width, m.height = c, size[0], size[1]
		p := dm.Peer{ID: "device-a", Name: "Mini", Online: true, Mode: "automatic", Destinations: true}
		other := p
		other.ID = "device-b"
		m.refresh(dm.Snapshot{Peers: []dm.Peer{p, other}})
		pressMenuKey(t, &m, tea.KeyCtrlP)
		if !strings.Contains(ansi.Strip(m.View()), "s Settings") {
			t.Fatal("hidden action", m.View())
		}
		late := peerSettingRune(&m, "s")
		pressMenuKey(t, &m, tea.KeyEsc, tea.KeyDown)
		read := peerSettingRune(&m, "s")
		receivingStep(&m, late())
		if !m.remote.loading || m.remote.peer.ID != other.ID {
			t.Fatal("late response changed peer")
		}
		receivingStep(&m, read())
		m.snap.Peers = []dm.Peer{other, p}
		pressMenuKey(t, &m, tea.KeyEnter, tea.KeyDown, tea.KeyEnter, tea.KeyEnter)
		if !m.remote.review || len(c.seen) != 2 {
			t.Fatal("Enter applied without confirmation")
		}
		m.width = 60
		if peerSettingRune(&m, "a") != nil {
			t.Fatal("applied from a hidden screen")
		}
		m.width = size[0]
		apply := peerSettingRune(&m, "a")
		if apply == nil || peerSettingRune(&m, "a") != nil || !m.remote.applying {
			t.Fatal("expected exactly one change")
		}
		receivingStep(&m, apply())
		req := c.seen[2]
		if req.Peer != other.ID || req.Revision != "before" || req.Edit.Value != "manual" || !strings.Contains(m.View(), "Applied on Mini") {
			t.Fatal(req, m.View())
		}
		pressMenuKey(t, &m, tea.KeyDown, tea.KeyEnter, tea.KeyEnter)
		if m.remote.review || !strings.Contains(m.View(), "Unavailable") {
			t.Fatal("unavailable inbox selected")
		}
		pressMenuKey(t, &m, tea.KeyDown, tea.KeyEnter)
		c.failure = errors.New("result unknown")
		receivingStep(&m, peerSettingRune(&m, "a")())
		if m.remote.draft != nil || m.remote.settings.Revision != "" || !strings.Contains(m.View(), "result unknown") || strings.Contains(m.View(), "Applied on") {
			t.Fatal("outcome was uncertain", m.View())
		}
		pressMenuKey(t, &m, tea.KeyEsc)
		if m.page != pagePeers || m.inspectID != other.ID || len(c.requests) > 0 {
			t.Fatal("lost selected device or started a transfer")
		}
	}
}

func TestPeerSettingsRefuseOpenLANAndIgnoreForeignReplies(t *testing.T) {
	m := reference(t)
	c := &settingsClient{}
	m.client = c
	m.width, m.height = 72, 20
	p := dm.Peer{ID: "a", Name: "Shared", Mode: "manual", Online: true}
	m.refresh(dm.Snapshot{LAN: "open", Peers: []dm.Peer{p}})
	if m.openPeerSettings(p) != nil || !strings.Contains(m.View(), "private group") || !strings.Contains(m.View(), "Cascade → YOLO") {
		t.Fatal("Open LAN must explain how to opt in without requesting access", m.View())
	}
	m.snap.LAN = "named"
	c.failure = errors.New("access refused · ask the receiver owner for a settings grant")
	receivingStep(&m, m.openPeerSettings(p)())
	if !strings.Contains(m.View(), "peer admin list") || !strings.Contains(m.View(), "Cascade → YOLO") {
		t.Fatal("missing the two routes to remote settings", m.View())
	}
	c.failure = nil
	bad := m.openPeerSettings(p)().(peerSettingsResult)
	bad.settings.Receiver = "other"
	receivingStep(&m, bad)
	if !strings.Contains(m.View(), "Result unknown") || m.remote.settings.Revision != "" {
		t.Fatal("accepted wrong device")
	}
}

func TestPeerSettingsReviewShowsWideLabelSuffix(t *testing.T) {
	m := reference(t)
	m.page = pagePeerSettings
	m.width, m.height = 72, 20
	before, after := strings.Repeat("備", 39)+"甲", strings.Repeat("備", 39)+"乙"
	m.remote = peerSettingsPage{
		peer: dm.Peer{ID: "receiver", Name: "Studio"},
		settings: dm.PeerSettings{Mode: "automatic", Destinations: []dm.EditableDestination{{
			ID: "folder", Label: before, Rename: true,
			Senders: []dm.SenderPermission{{Device: "sender"}},
		}}},
		review: true, row: 1, draft: &dm.PeerEdit{Kind: "rename", Value: after},
	}
	if v := ansi.Strip(m.View()); !strings.Contains(v, "甲") || !strings.Contains(v, "乙") || !strings.Contains(v, "folder stays in place") {
		t.Fatal("rename cannot be verified", v)
	}
	m.remote.row = 2
	m.remote.draft = &dm.PeerEdit{Kind: "allow", Value: "sender"}
	if v := ansi.Strip(m.View()); !strings.Contains(v, "甲") || !strings.Contains(v, "sender") {
		t.Fatal("destination or sender missing", v)
	}
}
