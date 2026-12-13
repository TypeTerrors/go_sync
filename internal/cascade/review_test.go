package cascade

import (
	"slices"
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/charmbracelet/x/ansi"
)

func TestReviewDefaultAndFrozenReceiverChoices(t *testing.T) {
	m := reference(t)
	c := &testClient{}
	m.client = c
	m.width, m.height = 72, 20
	m.snap.Jobs = nil
	m.snap.Peers = []dm.Peer{
		{ID: "ea1700", Name: "Storage", Online: true, Destinations: true, Mode: "manual"},
		{ID: "fb8200", Name: "Storage", Online: false},
		{ID: "cc0100", Name: "Third", Online: true, Mode: "off"},
	}
	m.targets = map[string]bool{"ea1700": true, "fb8200": true, "cc0100": true}
	m.snap.Preferences = map[string]dm.Choice{"fb8200": {ID: "old", Revision: 1, Label: "Films"}}
	request := m.request("https://example.test/clip.bin")
	if cmd := m.submit([]dm.Request{request}); cmd != nil || m.review == nil {
		t.Fatal("single download skipped receiver review")
	}
	for _, value := range []string{"Selected devices only", "ea1700 → Default inbox · approval", "fb8200 → Films · offline", "cc0100 → Default inbox · unavailable"} {
		if v := ansi.Strip(m.View()); !strings.Contains(v, value) {
			t.Fatal(value, v)
		}
	}
	m.snap.Preferences["fb8200"] = dm.Choice{ID: "new", Revision: 2, Label: "New"}
	m.snap.Preferences["ea1700"] = dm.Choice{ID: "late", Revision: 3, Label: "Late"}
	m.snap.Peers = nil
	request.Peers[0] = "changed"
	if len(c.requests) != 0 {
		t.Fatal("preview started a job")
	}
	cmd := m.key("enter")
	if cmd == nil {
		t.Fatal("missing submission")
	}
	cmd()
	r := c.requests[0]
	if !r.ReviewedRoutes || !slices.Equal(r.Peers, []string{"cc0100", "ea1700", "fb8200"}) || len(r.Destinations) != 1 || r.Destinations["fb8200"].ID != "old" {
		t.Fatal("target or folder changed after review", r)
	}
}

func TestFolderChoiceCannotChangeRecipients(t *testing.T) {
	m := reference(t)
	m.snap.Jobs = nil
	m.snap.Peers = []dm.Peer{{ID: "one", Name: "One", Mode: "automatic", Online: true, Destinations: true}, {ID: "two", Name: "Two", Mode: "automatic", Online: true, Destinations: true}}
	m.snap.Preferences = map[string]dm.Choice{"one": {ID: "a", Label: "Clips", Revision: 1}}
	m.editTargets()
	m.targetKey("down")
	m.targetKey(" ")
	m.targetKey("down")
	if m.targetKey("right") != nil || m.options != nil || m.targetDraft["two"] {
		t.Fatal("opened a folder on an excluded receiver")
	}
	m.targetKey("up")
	m.targetKey("right")
	m.receivedOptions(optionsResult{seq: m.optionSeq, book: dm.DestinationBook{Entries: []dm.Destination{{ID: "a", Label: "Clips", Revision: 1, Available: true}}}})
	m.optionKey("enter")
	m.targetKey("enter")
	m.snap.Preferences = nil
	m.snap.Peers = nil
	r := m.request("https://example.test/clip.bin")
	if !slices.Equal(r.Peers, []string{"one"}) || r.Destinations["one"].ID != "a" {
		t.Fatal("an explicit folder matching the preference was dropped", r)
	}
}

func TestOnlyAllRowCanRemoveTheLastTarget(t *testing.T) {
	m := reference(t)
	m.width, m.height = 72, 20
	m.snap.Peers = []dm.Peer{
		{ID: "one", Name: "One", Online: true, Mode: "automatic", Destinations: true},
		{ID: "two", Name: "Two"},
	}
	m.snap.Preferences = nil
	m.editNextTargets()
	m.targetKey("down")
	m.targetKey(" ")
	m.targetKey(" ")
	if !m.targetDraft["one"] || !strings.Contains(ansi.Strip(m.View()), "select All eligible devices above") {
		t.Fatal("toggling the only receiver widened the next download", m.View())
	}
	m.targetKey("down")
	m.targetKey(" ")
	m.targetKey("up")
	m.targetKey(" ")
	if m.targetDraft["one"] || !m.targetDraft["two"] {
		t.Fatal("unable to replace the sole receiver")
	}
	m.targetKey("up")
	m.targetKey(" ")
	m.targetKey("down")
	m.targetKey("down")
	if len(m.targetDraft) != 0 || !strings.Contains(ansi.Strip(m.View()), "reconnect to request") {
		t.Fatal("the All row should preserve offline guidance", m.View())
	}
}
