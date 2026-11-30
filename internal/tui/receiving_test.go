package tui

import (
	"strings"
	"testing"
	"time"

	sessions "github.com/TypeTerrors/go_sync/internal/sessionmodel"
)

func TestAutomaticReviewStartsWithoutReceiverApproval(t *testing.T) {
	m, client := testModel()
	m.source = t.TempDir()
	m.value.Peers = []sessions.Peer{{ID: "receiver", Name: "Receiver", Compatible: true,
		ReceiveMode: "automatic", ReceiveFolder: "GoSync Incoming", LastSeen: time.Now()}}
	m.refreshLists()
	m.selected["receiver"] = true
	m.page = reviewPage
	view := m.content()
	for _, want := range []string{"GoSync Incoming", "Receivers start automatically", "No receiving window or approval is needed"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in %s", want, view)
		}
	}
	if strings.Contains(view, "must accept") || strings.Contains(view, "requires approval") {
		t.Fatal("automatic sender flow asks someone to visit the receiver")
	}
	m, command := key(m, "enter")
	if command == nil {
		t.Fatal("ready automatic peer did not start")
	}
	m, _ = apply(m, command())
	if len(client.created) != 1 || len(client.accepted) != 0 || m.page != detailPage {
		t.Fatal("starting an automatic transfer should only create the sender session")
	}
}

func TestUnavailableReceivingModeCannotBeSelectedOrStarted(t *testing.T) {
	for _, peer := range []sessions.Peer{
		{ID: "off", Compatible: true, ReceiveMode: "off"},
		{ID: "broken", Compatible: true, ReceiveMode: "automatic", ReceiveError: "Incoming folder needs attention"},
		{ID: "future", Compatible: true, ReceiveMode: "unknown"},
	} {
		t.Run(peer.ID, func(t *testing.T) {
			m, client := testModel()
			m.page = peersPage
			m.value.Peers = []sessions.Peer{peer}
			m.refreshLists()
			m, _ = key(m, " ")
			if len(m.selectedPeers()) != 0 {
				t.Fatal("selected unavailable receiver")
			}
			// A peer can become unavailable after it was selected. Recheck the
			// latest snapshot instead of sending from cached review information.
			m.selected[peer.ID] = true
			m.page = reviewPage
			m, command := key(m, "enter")
			if command != nil || len(client.created) != 0 || m.problem == "" {
				t.Fatal("started after receiver became unavailable")
			}
		})
	}
}

func TestManualAndLegacyReceiversAreNotAdvertisedAsAutomatic(t *testing.T) {
	for _, mode := range []string{"", "manual"} {
		m, _ := testModel()
		m.value.Peers = []sessions.Peer{{ID: "legacy", Name: "Old peer", Compatible: true, ReceiveMode: mode}}
		m.refreshLists()
		m.selected["legacy"] = true
		m.page = reviewPage
		if view := m.content(); !strings.Contains(view, "manual receivers require approval") || strings.Contains(view, "No receiving window") {
			t.Fatalf("manual receiver falsely promised automatic delivery: %s", view)
		}
	}
}

func TestLocalReceivingFolderAndErrorsAreVisibleAndEscaped(t *testing.T) {
	m, _ := testModel()
	m.value.Receiving = &sessions.ReceivingConfig{Mode: "automatic", Folder: "/incoming/\x1b[31mfolder", Error: "disk\x1b[2J needs attention"}
	view := m.content()
	if !strings.Contains(view, "Incoming: automatic") || !strings.Contains(view, "/incoming/folder") || !strings.Contains(view, "Incoming attention: disk needs attention") {
		t.Fatal(view)
	}
	if strings.Contains(view, "\x1b[2J") || strings.Contains(view, "\x1b[31m") {
		t.Fatal("receiving information injected terminal controls")
	}
}

func TestQueuedAutomaticOfferDoesNotAskForAcceptance(t *testing.T) {
	m, _ := testModel()
	m.page, m.currentID = detailPage, "queued"
	m.value.Receiving = &sessions.ReceivingConfig{Mode: "automatic", Folder: "/incoming"}
	m.value.Sessions = []sessions.Session{{ID: "queued", Role: "receive", State: "offered"}}
	if view := m.content(); !strings.Contains(view, "Waiting for automatic receiving") || strings.Contains(view, "Choose destination and accept") {
		t.Fatal(view)
	}
	m, command := key(m, "a")
	if command != nil || m.page != detailPage || m.acceptingID != "" {
		t.Fatal("queued automatic offer opened a mandatory destination picker")
	}
}
