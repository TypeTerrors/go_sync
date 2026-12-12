package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sessions "github.com/TypeTerrors/go_sync/internal/sessionmodel"
	"github.com/TypeTerrors/go_sync/internal/telemetry"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type fakeClient struct {
	snapshot                    sessions.Snapshot
	err                         error
	created                     []sessions.CreateRequest
	accepted                    [][2]string
	finished, canceled, resumed []string
	permanent                   []bool
}

func (f *fakeClient) Snapshot(context.Context) (sessions.Snapshot, error) { return f.snapshot, f.err }
func (f *fakeClient) Create(_ context.Context, r sessions.CreateRequest) (sessions.Session, error) {
	f.created = append(f.created, r)
	return sessions.Session{ID: "created"}, f.err
}
func (f *fakeClient) Accept(_ context.Context, id, path string) (sessions.Session, error) {
	f.accepted = append(f.accepted, [2]string{id, path})
	return sessions.Session{ID: id}, f.err
}
func (f *fakeClient) Finish(_ context.Context, id string) error {
	f.finished = append(f.finished, id)
	return f.err
}
func (f *fakeClient) Cancel(_ context.Context, id string) error {
	f.canceled = append(f.canceled, id)
	return f.err
}
func (f *fakeClient) Resume(_ context.Context, id string) error {
	f.resumed = append(f.resumed, id)
	return f.err
}
func (f *fakeClient) AddPeer(context.Context, string) (sessions.Peer, error) {
	return sessions.Peer{}, f.err
}
func (f *fakeClient) Permanent(_ context.Context, on bool) error {
	f.permanent = append(f.permanent, on)
	return f.err
}

func testModel() (model, *fakeClient) {
	f := &fakeClient{snapshot: sessions.Snapshot{Protocol: sessions.Protocol, PID: 123, Updated: time.Now(), Device: sessions.Peer{Name: "Local"}}}
	m := newModel(context.Background(), f, Options{})
	m.value = f.snapshot
	m.lastResponse = time.Now()
	m.polling = false
	m.height = 60
	return m, f
}
func apply(m model, msg tea.Msg) (model, tea.Cmd) {
	updated, cmd := m.Update(msg)
	return updated.(model), cmd
}
func key(m model, key string) (model, tea.Cmd) {
	types := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "ctrl+c": tea.KeyCtrlC, "ctrl+s": tea.KeyCtrlS, "ctrl+n": tea.KeyCtrlN, "pgdown": tea.KeyPgDown, "down": tea.KeyDown}
	if kind, ok := types[key]; ok {
		return apply(m, tea.KeyMsg{Type: kind})
	}
	return apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
}

func TestDirectoryPickerAcceptsEmptyFoldersAndOnlyExplicitCreation(t *testing.T) {
	root := t.TempDir()
	listed := readDirectory(root, false)().(directoryMsg)
	if listed.err != nil || len(listed.items) != 2 {
		t.Fatalf("empty listing: %+v", listed)
	}
	chosen := chooseDirectory(root)().(chosenFolderMsg)
	if chosen.err != nil || chosen.path != root {
		t.Fatalf("empty directory rejected: %+v", chosen)
	}
	file := filepath.Join(root, "download.partial")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if chosen = chooseDirectory(file)().(chosenFolderMsg); chosen.err == nil {
		t.Fatal("accepted regular file instead of directory")
	}
	newDir := filepath.Join(root, "new download")
	if readDirectory(newDir, false)().(directoryMsg).err == nil {
		t.Fatal("missing directory accepted")
	}
	if _, err := os.Stat(newDir); !os.IsNotExist(err) {
		t.Fatal("browsing created a directory")
	}
	if got := readDirectory(newDir, true)().(directoryMsg); got.err != nil {
		t.Fatal(got.err)
	}
	if got := readDirectory(root, false)().(directoryMsg); len(got.items) != 3 {
		t.Fatalf("picker showed files: %+v", got.items)
	}
}

func TestNewTransferRequiresFolderSelectionPeersAndReview(t *testing.T) {
	m, f := testModel()
	m.value.Peers = []sessions.Peer{{ID: "b", Name: "Receiver B", Compatible: true}, {ID: "c", Name: "Receiver C", Compatible: true}}
	m.refreshLists()
	m, cmd := key(m, "n")
	if m.page != folderPage || cmd == nil {
		t.Fatal("new did not open folder picker")
	}
	m, cmd = apply(m, directoryMsg{version: m.directoryVersion, path: t.TempDir()})
	m, cmd = key(m, "ctrl+s")
	m, _ = apply(m, cmd())
	if m.page != peersPage || m.source == "" {
		t.Fatal("folder selection did not advance")
	}
	m, _ = key(m, "enter")
	if m.page != peersPage || len(f.created) != 0 {
		t.Fatal("continued without receiver")
	}
	m, _ = key(m, " ")
	m.peers.Select(1)
	m, _ = key(m, " ")
	m, _ = key(m, "enter")
	if m.page != reviewPage || len(f.created) != 0 {
		t.Fatal("created before review")
	}
	m, cmd = key(m, "enter")
	if !m.busy {
		t.Fatal("create action not protected against duplicate input")
	}
	_, duplicate := key(m, "enter")
	if duplicate != nil {
		t.Fatal("duplicate create while request pending")
	}
	m, _ = apply(m, cmd())
	if len(f.created) != 1 || len(f.created[0].Peers) != 2 || f.created[0].Folder != m.source || m.currentID != "created" || m.page != detailPage {
		t.Fatalf("create outcome: %+v %+v", m, f.created)
	}
}

func TestTypedDirectoryAndStaleAsyncListing(t *testing.T) {
	m, _ := testModel()
	m, _ = key(m, "n")
	stale := m.directoryVersion
	command := m.requestDirectory(t.TempDir(), false)
	m, _ = apply(m, directoryMsg{version: stale, path: "/incorrect"})
	if m.directory == "/incorrect" {
		t.Fatal("old filesystem response replaced new selection")
	}
	m, _ = apply(m, command())
	want := m.directory
	if m.path.Position() != len([]rune(want)) {
		t.Fatal("browsing left the typed path cursor in the middle")
	}
	m, _ = key(m, "tab")
	if !m.path.Focused() {
		t.Fatal("typing did not focus path input")
	}
	m, cmd := key(m, "enter")
	m, _ = apply(m, cmd())
	if m.source != want || m.page != peersPage {
		t.Fatal("typed folder not selected")
	}
}

func TestPeerSelectionUsesIDsAndRefusesMissingOrIncompatiblePeers(t *testing.T) {
	m, f := testModel()
	m.page = peersPage
	m.value.Peers = []sessions.Peer{{ID: "b", Name: "First", Compatible: true}, {ID: "c", Name: "Second", Compatible: false}}
	m.refreshLists()
	m, _ = key(m, " ")
	m.peers.Select(1)
	m, _ = key(m, " ")
	if got := m.selectedPeers(); len(got) != 1 || got[0] != "b" {
		t.Fatalf("selection: %v", got)
	}
	m.value.Peers = []sessions.Peer{{ID: "c", Name: "Before", Compatible: true}, {ID: "b", Name: "Renamed", Compatible: true}}
	m.refreshLists()
	if got := m.selectedPeers(); len(got) != 1 || got[0] != "b" {
		t.Fatalf("reordering changed selection: %v", got)
	}
	m, _ = key(m, "enter")
	m.value.Peers = nil
	m, cmd := key(m, "enter")
	if cmd != nil || len(f.created) != 0 || !strings.Contains(m.problem, "no longer available") {
		t.Fatal("created with disappeared peer")
	}
}

func TestPeerDescriptionDoesNotPromiseCurrentReachability(t *testing.T) {
	for _, p := range []sessions.Peer{{}, {LastSeen: time.Now().Add(-time.Hour)}} {
		text := peerDescription(p)
		if strings.Contains(strings.ToLower(text), "available") || (!strings.Contains(text, "last reached") && !strings.Contains(text, "not measured")) {
			t.Fatalf("dishonest peer description %q", text)
		}
	}
}

func TestIncomingOfferNeedsExplicitDestinationAndAcceptance(t *testing.T) {
	m, f := testModel()
	m.value.Insecure = true
	m.value.Sessions = []sessions.Session{{ID: "incoming", Role: "receive", State: "offered"}}
	m.page = detailPage
	m.currentID = "incoming"
	m, _ = key(m, "a")
	if m.page != folderPage || m.acceptingID != "incoming" || !strings.Contains(m.View(), "unauthenticated") {
		t.Fatal("offer did not disclose trust and show destination picker")
	}
	m, _ = key(m, "esc")
	if len(f.accepted) != 0 || len(f.canceled) != 0 {
		t.Fatal("picker cancellation changed session")
	}
	m, _ = key(m, "a")
	m, cmd := apply(m, chosenFolderMsg{path: t.TempDir()})
	if !m.busy || cmd == nil {
		t.Fatal("accept not submitted")
	}
	m, _ = apply(m, cmd())
	if len(f.accepted) != 1 || f.accepted[0][0] != "incoming" || m.page != detailPage {
		t.Fatal("wrong incoming session accepted")
	}
}

func TestFinishCancelConfirmAndQuitOnlyDetaches(t *testing.T) {
	for _, action := range []string{"f", "c"} {
		t.Run(action, func(t *testing.T) {
			m, f := testModel()
			m.page = detailPage
			m.currentID = "job"
			m.value.Sessions = []sessions.Session{{ID: "job", Role: "send", State: "watching"}}
			m, _ = key(m, action)
			if m.page != confirmPage || len(f.finished)+len(f.canceled) != 0 {
				t.Fatal("action did not wait for confirmation")
			}
			m, _ = key(m, "esc")
			if m.page != detailPage || len(f.finished)+len(f.canceled) != 0 {
				t.Fatal("escape ran action")
			}
			m, _ = key(m, action)
			m, cmd := key(m, "enter")
			m, _ = apply(m, cmd())
			if len(f.finished)+len(f.canceled) != 1 || m.page != detailPage {
				t.Fatal("confirmed action did not run")
			}
		})
	}
	for _, quit := range []string{"q", "ctrl+c"} {
		m, f := testModel()
		_, cmd := key(m, quit)
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatal("quit not emitted")
		}
		if len(f.canceled) != 0 {
			t.Fatal("quit canceled transfer")
		}
	}
}

func TestOperationErrorsAreVisibleAndRetryGated(t *testing.T) {
	m, f := testModel()
	m.page = detailPage
	m.currentID = "job"
	m.value.Sessions = []sessions.Session{{ID: "job", Role: "receive", State: "watching"}}
	_, cmd := key(m, "r")
	if cmd != nil {
		t.Fatal("resumed active job")
	}
	m.value.Sessions[0].State = "attention"
	f.err = errors.New("destination is owned by another job")
	m, cmd = key(m, "r")
	m, _ = apply(m, cmd())
	if m.busy || !strings.Contains(m.View(), "owned by another job") || len(f.resumed) != 1 {
		t.Fatal("operation failure lost")
	}
}

func TestRatesResetAndHistoricalSnapshotHasNoLiveClaims(t *testing.T) {
	m, _ := testModel()
	now := time.Now()
	m.value.Updated = now.Add(-time.Second)
	m.value.Sessions = []sessions.Session{{ID: "job", MetricsGeneration: "first-engine", Metrics: telemetry.Metrics{PayloadSent: 100, PayloadReceived: 200}}}
	next := m.value
	next.Updated = now
	next.Sessions = []sessions.Session{{ID: "job", MetricsGeneration: "first-engine", Metrics: telemetry.Metrics{PayloadSent: 1124, PayloadReceived: 2248}}}
	m.updateRates(next)
	if got := m.rates["job"]; got.sent != 1024 || got.received != 2048 {
		t.Fatalf("rate %+v", got)
	}
	next.Sessions[0].Metrics.PayloadReceived = 0
	m.updateRates(next)
	if len(m.rates) != 0 {
		t.Fatal("counter reset produced rate")
	}
	next.PID++
	m.updateRates(next)
	if len(m.rates) != 0 {
		t.Fatal("restart produced rate")
	}
	m.page = detailPage
	m.currentID = "job"
	m.value.Updated = now.Add(-time.Minute)
	view := m.View()
	if m.ready() || !strings.Contains(view, "historical") || strings.Contains(view, "/s") {
		t.Fatalf("stale telemetry claimed live: %s", view)
	}
	if !strings.Contains(view, "not a completion percentage") {
		t.Fatal("missing payload limitation")
	}
}

func TestSessionRestartWithLargerCountersDoesNotProduceFalseRate(t *testing.T) {
	m, _ := testModel()
	now := time.Now()
	m.value.Updated = now.Add(-time.Second)
	m.value.Sessions = []sessions.Session{{ID: "job", MetricsGeneration: "engine-before-resume", Metrics: telemetry.Metrics{PayloadSent: 100, PayloadReceived: 100}}}
	next := m.value
	next.Updated = now
	next.Sessions = []sessions.Session{{ID: "job", MetricsGeneration: "engine-after-resume", Metrics: telemetry.Metrics{PayloadSent: 120, PayloadReceived: 120}}}
	m.updateRates(next)
	if len(m.rates) != 0 {
		t.Fatal("same PID/job with a new engine generation produced a false rate")
	}
	m.value = next
	next.Updated = now.Add(time.Second)
	next.Sessions = []sessions.Session{{ID: "job", MetricsGeneration: "engine-after-resume", Metrics: telemetry.Metrics{PayloadSent: 140, PayloadReceived: 140}}}
	m.updateRates(next)
	if got, ok := m.rates["job"]; !ok || got.sent != 20 || got.received != 20 {
		t.Fatalf("comparable new-generation snapshots lost: %+v", m.rates)
	}
	m.value.Sessions[0].MetricsGeneration = ""
	next.Sessions[0].MetricsGeneration = ""
	m.updateRates(next)
	if len(m.rates) != 0 {
		t.Fatal("missing generation claimed comparable counters")
	}
}

func TestUnavailableNullSnapshotsAndUnsafePeerText(t *testing.T) {
	m, _ := testModel()
	m, _ = apply(m, snapshotMsg{err: errors.New("connection refused")})
	if m.ready() || !strings.Contains(m.View(), "Start the existing") {
		t.Fatal("missing daemon guidance")
	}
	m, _ = apply(m, snapshotMsg{value: sessions.Snapshot{Protocol: sessions.Protocol, PID: 1, Updated: time.Now()}})
	if !m.ready() || !strings.Contains(m.View(), "No transfer sessions") {
		t.Fatal("nil slices not handled")
	}
	malicious := "hello\x1b]52;c;attack\x07\x1b[2J\n\u202e world"
	if got := clean(malicious); strings.ContainsAny(got, "\x1b\x07\n\u202e") || strings.Contains(got, "attack") {
		t.Fatalf("unsafe render %q", got)
	}
	m.value.Peers = []sessions.Peer{{ID: "peer", Name: malicious, Compatible: true}}
	m.page = peersPage
	m.refreshLists()
	if strings.Contains(ansi.Strip(m.View()), "attack") {
		t.Fatal("peer ANSI reached terminal")
	}
	m.page = folderPage
	m.path.SetValue("/folder/\u202evisual-spoof")
	before := m.path.Value()
	if strings.ContainsRune(m.View(), '\u202e') {
		t.Fatal("directional formatting reached terminal path view")
	}
	if m.path.Value() != before {
		t.Fatal("rendering modified actual filesystem path")
	}
}

func TestOnlyOnePollInFlightAndStartupOptions(t *testing.T) {
	m, f := testModel()
	m.initialNew = true
	m, _ = apply(m, snapshotMsg{value: f.snapshot})
	if m.page != folderPage || m.initialNew {
		t.Fatal("new startup option ignored")
	}
	m.polling = false
	if m.requestSnapshot() == nil || m.requestSnapshot() != nil {
		t.Fatal("overlapping local requests")
	}
	m = newModel(context.Background(), f, Options{SessionID: "incoming"})
	if m.page != detailPage || m.currentID != "incoming" {
		t.Fatal("session startup option ignored")
	}
}

func TestPermanentSyncActionIsSeparateFromSessionCancel(t *testing.T) {
	m, f := testModel()
	m.value.Permanent = &sessions.PermanentStatus{Configured: true, Running: true}
	m, _ = key(m, "p")
	if m.page != confirmPage || len(f.permanent) != 0 || !strings.Contains(m.View(), "Temporary transfer sessions") {
		t.Fatal("permanent action needs confirmation")
	}
	m, cmd := key(m, "enter")
	m, _ = apply(m, cmd())
	if len(f.permanent) != 1 || f.permanent[0] || len(f.canceled) != 0 || m.page != homePage {
		t.Fatal("permanent action affected sessions")
	}
}

func TestPermanentFailureReturnsToHomeWithError(t *testing.T) {
	m, f := testModel()
	m.value.Permanent = &sessions.PermanentStatus{Configured: true, Running: true}
	f.err = errors.New("service refused request")
	m, _ = key(m, "p")
	m, command := key(m, "enter")
	m, _ = apply(m, command())
	if m.page != homePage || m.busy || !strings.Contains(m.View(), "service refused request") {
		t.Fatal("permanent error lost its context")
	}
}

func TestDetailsRemainScrollableInSmallTerminal(t *testing.T) {
	m, _ := testModel()
	m.page = detailPage
	m.currentID = "job"
	m.value.Sessions = []sessions.Session{{ID: "job", Role: "send", State: "watching", Error: strings.Repeat("Long detail ", 150)}}
	m, _ = apply(m, tea.WindowSizeMsg{Width: 48, Height: 20})
	initial := m.View()
	if !strings.Contains(initial, "PgUp/PgDn") {
		t.Fatal("long view has no scroll hint")
	}
	m, _ = key(m, "pgdown")
	if m.View() == initial {
		t.Fatal("long detail cannot scroll")
	}
	for _, line := range strings.Split(m.View(), "\n") {
		if ansi.StringWidth(line) > 48 {
			t.Fatalf("line overflow: %q", line)
		}
	}
}

func TestFilteredRefreshKeepsSelectedIdentityOnBothPages(t *testing.T) {
	m, _ := testModel()
	m.value.Peers = []sessions.Peer{
		{Name: "Mini", ID: "mini", Compatible: true}, {Name: "Studio", ID: "studio", Compatible: true},
	}
	m.value.Sessions = []sessions.Session{
		{ID: "one", Label: "Rushes"}, {ID: "two", Label: "Clips"},
	}
	m.refreshLists()
	for _, k := range []string{"/", "Clips", "enter"} {
		m, _ = key(m, k)
	}
	if selectedID(m.rows) != "two" || len(m.rows.VisibleItems()) != 1 || !strings.Contains(m.View(), "Esc Clear filter") {
		t.Fatalf("session filter broken: %s", m.View())
	}
	m.page = peersPage
	for _, k := range []string{"/", "Studio", "enter"} {
		m, _ = key(m, k)
	}
	m.value.Peers = append(m.value.Peers, sessions.Peer{Name: "A Studio", ID: "other", Compatible: true})
	m.value.Sessions = append(m.value.Sessions, sessions.Session{ID: "three", Label: "Clips from yesterday", Created: time.Now()})
	m.refreshLists()
	if selectedID(m.rows) != "two" || selectedID(m.peers) != "studio" || len(m.peers.VisibleItems()) != 2 {
		t.Fatalf("wrong row after snapshot: %v %v", m.rows.VisibleItems(), m.peers.VisibleItems())
	}
	m, _ = key(m, " ")
	m, _ = key(m, "esc")
	if m.page != peersPage || len(m.peers.VisibleItems()) != 3 || selectedID(m.peers) != "studio" || !m.selected["studio"] || len(m.selectedPeers()) != 1 {
		t.Fatal("clearing the filter must keep the marked receiver and selection")
	}
	m.page = homePage
	m, _ = key(m, "esc")
	if selectedID(m.rows) != "two" || len(m.rows.VisibleItems()) != 3 || strings.Contains(m.View(), "Esc Clear filter") {
		t.Fatal("failed to clear session filter")
	}
}

func TestFiltersKeepMidQueryEditingAndEmptyResults(t *testing.T) {
	m, _ := testModel()
	m.value.Sessions = []sessions.Session{{ID: "one", Label: "Clips"}}
	m.refreshLists()
	for _, k := range []string{"/", "Clps"} {
		m, _ = key(m, k)
	}
	for i := 0; i < 2; i++ {
		m, _ = apply(m, tea.KeyMsg{Type: tea.KeyLeft})
	}
	m.refreshLists()
	m, _ = key(m, "i")
	if m.rows.FilterValue() != "Clips" || selectedID(m.rows) != "one" {
		t.Fatal("refresh moved the cursor in a filter")
	}
	m, _ = key(m, "zzzz")
	if len(m.rows.VisibleItems()) != 0 {
		t.Fatal("retained a stale match")
	}
	m, _ = key(m, "esc")
	if len(m.rows.VisibleItems()) != 1 {
		t.Fatal("empty matches could not be cleared")
	}
}
