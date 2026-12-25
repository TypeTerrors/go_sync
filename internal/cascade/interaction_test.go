package cascade

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
	lip "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

type testClient struct{ requests []dm.Request }

func (c *testClient) Download(_ context.Context, r dm.Request) (string, error) {
	c.requests = append(c.requests, r)
	return "new-job", nil
}
func (*testClient) DownloadView(context.Context, string) (dm.Snapshot, error) {
	return dm.Snapshot{}, nil
}

func TestIndirectPeersAndNewArrival(t *testing.T) {
	m := reference(t)
	m.width, m.height, m.sidebar = 92, 27, true
	s := m.snap
	s.Peers = s.Peers[:1]
	s.Jobs[0].Progress[2].Mode = ""
	s.Jobs[0].Progress[2].Latency = 0
	s.Jobs[0].State = dm.Complete
	m.refresh(s)
	if view := ansi.Strip(m.View()); !strings.Contains(view, "3 peers online") || !strings.Contains(view, "Relayed") {
		t.Fatalf("indirect peer missing\n%s", view)
	}
	newJob := s.Jobs[0]
	newJob.ID, newJob.State = "second", dm.Running
	next := s
	next.Jobs = []dm.Job{newJob, s.Jobs[0]}
	m.refresh(next)
	if m.jobID != newJob.ID {
		t.Fatal("new arrival hidden behind old completed job")
	}
	m.refresh(s)
	m.key("3")
	m.key("enter")
	m.refresh(next)
	if m.jobID != s.Jobs[0].ID {
		t.Fatal("arrival interrupted chunk inspection")
	}
}

func TestLocalPicker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix filenames and home directory")
	}
	m := reference(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, "file\x1b[2J.txt")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	m.width, m.height = 92, 27
	c := &testClient{}
	m.client = c
	m.updatePicker(m.pick(nil)())
	if view := m.View(); strings.Contains(view, "\x1b[2J") || !strings.Contains(ansi.Strip(view), "file.txt") {
		t.Fatalf("bad file listing: %q", view)
	}
	command := m.updatePicker(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("file was not selected")
	}
	updated, _ := m.Update(command())
	m = updated.(model)
	if len(c.requests) != 1 || c.requests[0].Source != file {
		t.Fatal("picker did not preserve the original path")
	}
	m.updatePicker(m.pick([]dm.Request{{Source: "http://example.org/file"}})())
	command = m.updatePicker(tea.KeyMsg{Type: tea.KeyCtrlD})
	if command == nil || command().(actionMsg).err != nil || len(c.requests) != 2 || c.requests[1].Folder != home {
		t.Fatal("picker did not select the current folder")
	}
}

func TestPasteAndHandleLateSnapshot(t *testing.T) {
	m := reference(t)
	c := &testClient{}
	m.client = c
	m.key("/")
	m.input.Reset()
	link := "magnet:?xt=urn:btih:" + strings.Repeat("1", 40) + "&dn=Demo"
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(link), Paste: true})
	next, cmd := next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("paste did not start download")
	}
	next, _ = next.Update(cmd())
	m = next.(model)
	if len(c.requests) != 1 || c.requests[0].Source != link || c.requests[0].CheckZIP || len(c.requests[0].Peers) > 0 {
		t.Fatal("incorrect paste request")
	}
	s := m.snap
	m.refresh(s) // An earlier IPC response can be in flight when add returns.
	s.Jobs = append(s.Jobs, dm.Job{ID: "new-job", Kind: "Magnet", Total: -1, Name: "Demo", State: dm.Waiting})
	m.refresh(s)
	if m.job().Name != "Demo" {
		t.Fatal("lost newly queued job")
	}
	m.key("f")
	if !strings.Contains(m.View(), "File names and sizes") {
		t.Fatal("missing metadata status")
	}
	m.key("esc")
	m.key("j")
	m.key("home")
	m.key("enter")
	if m.jobID != "first" || m.layout != transferView {
		t.Fatal("job list navigation failed")
	}
	m.key("c")
	if m.confirm == nil {
		t.Fatal("cancel had no confirmation")
	}
	m.key("esc")
	if m.confirm != nil || len(c.requests) != 1 {
		t.Fatal("esc did not preserve transfer")
	}
}

func TestSearchZIPReviewPerSelection(t *testing.T) {
	m := reference(t)
	m.width, m.height = 80, 24
	results := []catalog.Result{
		{Title: "Orbit", Link: "magnet:?xt=urn:btih:" + strings.Repeat("1", 40) + "&dn=Samples.zip"},
		{Title: "Samples.ZiP ", Link: strings.Repeat("2", 40)},
		{Title: "Report", Link: "https://example.org/report"},
	}
	m.results, m.filtered, m.row = results, results, 0
	m.key("D")
	if len(m.pending) != 1 || !m.pending[0].CheckZIP {
		t.Fatal("choosing a folder bypassed ZIP checks")
	}
	m.updatePicker(tea.KeyMsg{Type: tea.KeyEsc})
	for _, r := range results {
		m.marked[r.ID()] = true
	}
	m.key("d")
	if m.review == nil || len(m.review.requests) != len(results) {
		t.Fatal("missing batch review")
	}
	for i, r := range m.review.requests {
		if r.CheckZIP != (i == 0) || r.Source != results[i].Link {
			t.Errorf("wrong archive check for %q", results[i].Title)
		}
	}
}

func TestReviewZIPBeforeResume(t *testing.T) {
	for _, key := range []string{"p", "r"} {
		m := reference(t)
		c := &testClient{}
		m.client, m.width, m.height = c, 72, 20
		j := &m.snap.Jobs[0]
		j.Name, j.State, j.ReviewZIP = strings.Repeat("x", 240)+"actual.zip", dm.Paused, true
		m.key("3")
		if !strings.Contains(ansi.Strip(m.View()), "p Review ZIP") {
			t.Fatal("missing review hint")
		}
		if key == "r" {
			m.key("j")
		}
		m.key(key)
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "Download this unexpected ZIP?") || !strings.Contains(view, "actual.zip") {
			t.Fatal("missing warning or truncated filename", view)
		}
		m.key("esc")
		if m.confirm != nil || len(c.requests) != 0 {
			t.Fatal("escape approved a download")
		}
		m.key(key)
		cmd := m.key("y")
		if cmd == nil || cmd().(actionMsg).err != nil || len(c.requests) != 1 {
			t.Fatal("missing confirmation")
		}
		if r := c.requests[0]; !r.Confirm || r.Action != "resume" || r.ID != j.ID {
			t.Fatal("confirmation changed jobs", r)
		}
	}
}

func TestAddingExistingTransfer(t *testing.T) {
	for _, tt := range []struct{ state, hint string }{
		{dm.Paused, "p Resume"}, {dm.Failed, "r Retry"}, {dm.Waiting, "Already in Transfers"},
	} {
		t.Run(tt.state, func(t *testing.T) {
			m := reference(t)
			c := &testClient{}
			m.client = c
			m.snap.Jobs = append(m.snap.Jobs, dm.Job{ID: "new-job", Kind: "Magnet", Name: "Existing album", State: tt.state})
			m.key("/")
			cmd := m.send([]dm.Request{{Action: "add", Source: "repeat"}})
			next, _ := m.Update(cmd())
			m = next.(model)
			if len(c.requests) != 1 || m.jobID != "new-job" || m.layout != transferView || !m.transfer || m.input.Focused() {
				t.Fatal("duplicate did not select the original job")
			}
			if !strings.Contains(m.notice, tt.hint) || strings.Contains(m.notice, "Queued") || !strings.Contains(m.View(), tt.hint) {
				t.Fatal("misleading duplicate status", m.notice)
			}
			if tt.state == dm.Paused {
				cmd = m.key("p")
				if cmd == nil {
					t.Fatal("missing resume action")
				}
				cmd()
				if len(c.requests) != 2 || c.requests[1].ID != "new-job" || c.requests[1].Action != "resume" {
					t.Fatal("resume did not target the paused job")
				}
			}
		})
	}
}

func TestQueuedTransferSeenInEarlySnapshot(t *testing.T) {
	m := reference(t)
	m.client = &testClient{}
	cmd := m.send([]dm.Request{{Action: "add", Source: "first"}, {Action: "add", Source: "same hash"}})
	// Polling can deliver the new job before the add responses arrive.
	m.snap.Jobs = append(m.snap.Jobs, dm.Job{ID: "new-job", State: dm.Waiting})
	next, _ := m.Update(cmd())
	m = next.(model)
	if m.jobID != "new-job" || !strings.Contains(m.notice, "Queued 1") || !strings.Contains(m.notice, "1 already in Transfers") {
		t.Fatal(m.notice)
	}
}

func TestBatchMarkingAndReceiverChoice(t *testing.T) {
	m := reference(t)
	c := &testClient{}
	m.client = c
	m.key(" ")
	m.key("down")
	m.key(" ")
	m.key("u")
	m.key("down")
	m.key(" ")
	id := m.snap.Peers[0].ID
	s := m.snap
	s.Peers = slices.Clone(s.Peers)
	slices.Reverse(s.Peers)
	m.refresh(s)
	if m.snap.Peers[m.targetRow-1].ID != id {
		t.Fatal("lost receiver on peer refresh")
	}
	m.key("enter")
	m.key("u")
	m.key(" ")
	m.key("esc")
	m.key("o")
	m.key("3")
	m.key("2")
	cmd := m.key("d")
	if cmd != nil || m.review == nil || len(c.requests) != 0 {
		t.Fatal("expected batch review before queueing")
	}
	cmd = m.key("enter")
	if cmd == nil {
		t.Fatal("expected queue action")
	}
	cmd()
	if len(c.requests) != 2 {
		t.Fatal(c.requests)
	}
	for _, r := range c.requests {
		if !slices.Equal(r.Peers, []string{id}) {
			t.Fatal("escaped selection or reordered peers changed targets")
		}
	}
}

func TestSearchKeepsStableIDsAcrossBatches(t *testing.T) {
	m := reference(t)
	m.row = 3
	before := m.selection().ID()
	next, _ := m.Update(batchMsg{generation: m.generation, batch: catalog.Batch{Results: []catalog.Result{{Title: "New", Seeds: 900, Link: "new"}}}})
	m = next.(model)
	if m.selection().ID() != before || m.row != 4 {
		t.Error("late response moved selection")
	}
	next, _ = m.Update(batchMsg{generation: m.generation - 1, batch: catalog.Batch{Results: []catalog.Result{{Title: "Old", Seeds: 950, Link: "old"}}}})
	if next.(model).results[0].Title != "New" {
		t.Error("stale response reached the screen")
	}
}

func TestNewSearchResetsCategoryAndHonorsSavedSFW(t *testing.T) {
	m := reference(t)
	m.width, m.height = 72, 20
	m.search = func(_ context.Context, cfg catalog.Settings, query string) <-chan catalog.Batch {
		if query != "archive" {
			t.Fatalf("wrong query: %q", query)
		}
		rows := []catalog.Result{{Title: "Archive untagged", Link: "a"}, {Title: "Archive game", Categories: []string{"Games"}, Link: "b"}}
		if !cfg.SFWOnly {
			rows = append(rows, catalog.Result{Title: "Archive NSFW", Link: "c"})
		}
		ch := make(chan catalog.Batch, 1)
		ch <- catalog.Batch{Results: rows}
		close(ch)
		return ch
	}
	advance := func(cmd tea.Cmd) {
		t.Helper()
		for cmd != nil {
			next, more := m.Update(cmd())
			m, cmd = next.(model), more
		}
	}
	m.key("right")
	m.key("/")
	m.input.SetValue("archive")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	advance(cmd)
	if m.category != 0 || len(m.filtered) != 3 {
		t.Fatal("old tab hid fresh results")
	}
	m.key("right")
	if len(m.filtered) != 1 || m.selection().Link != "b" {
		t.Fatal("manual narrowing failed")
	}
	m.key("left")
	m.key("s")
	m.key("f")
	m.key("esc")
	if m.settings.SFWOnly || len(m.filtered) != 3 {
		t.Fatal("canceled SFW change applied")
	}
	m.key("s")
	if screen := ansi.Strip(m.View()); !strings.Contains(screen, "f SFW only  Off") || !strings.Contains(screen, "All categories") {
		t.Fatalf("no default toggle in compact view\n%s", screen)
	}
	m.key("f")
	m.key("a")
	if screen := ansi.Strip(m.View()); !strings.Contains(screen, "f SFW only  On") {
		t.Fatalf("enabling all providers changed the filter\n%s", screen)
	}
	m.marked["c"] = true
	old := m.generation
	advance(m.key("enter"))
	if len(m.filtered) != 2 || len(m.marked) != 0 || !m.settings.SFWOnly || !strings.Contains(ansi.Strip(m.View()), "SFW only") {
		t.Fatal("filter did not refresh existing results and marks")
	}
	next, _ = m.Update(batchMsg{generation: old, batch: catalog.Batch{Results: []catalog.Result{{Title: "Old", Link: "c"}}}})
	m = next.(model)
	if len(m.results) != 2 {
		t.Fatal("old response restored a filtered result")
	}
	m.key("s")
	m.key("f")
	advance(m.key("enter"))
	if m.settings.SFWOnly || len(m.results) != 3 || strings.Contains(ansi.Strip(m.View()), "SFW only") {
		t.Fatal("disabling SFW did not restore the entire search")
	}
	m.cancelSearch()
}

func TestFileProgressCrossesChunkBoundaries(t *testing.T) {
	p := dm.Progress{State: dm.Running}
	p.Verified.Set(1)
	for _, tc := range []struct {
		offset, length int64
		want           int
	}{
		{0, dm.ChunkSize, 0}, {dm.ChunkSize / 2, dm.ChunkSize, 50},
		{dm.ChunkSize + 220, 320, 100}, {0, 3 * dm.ChunkSize, 33},
		{dm.ChunkSize + dm.ChunkSize/4, dm.ChunkSize, 75},
	} {
		if got := fileProgress(p, tc.offset, tc.length); got != tc.want {
			t.Errorf("%+v: got %d", tc, got)
		}
	}
}

func TestColorAndUnicodeReflow(t *testing.T) {
	old := lip.ColorProfile()
	defer lip.SetColorProfile(old)
	for _, profile := range []termenv.Profile{termenv.TrueColor, termenv.Ascii} {
		lip.SetColorProfile(profile)
		m := reference(t)
		for i := range m.snap.Jobs[0].Progress {
			m.snap.Jobs[0].Progress[i].Name = strings.Repeat("界🌐", 36) + "\x1b[2J"
		}
		m.snap.Jobs[0].Files = make([]dm.File, 100)
		for i := range m.snap.Jobs[0].Files {
			m.snap.Jobs[0].Files[i] = dm.File{Name: strings.Repeat("映画", 80), Size: 100000000}
		}
		m.refresh(m.snap)
		for _, wh := range [][2]int{{72, 20}, {80, 24}, {92, 27}, {140, 40}} {
			m.width, m.height = wh[0], wh[1]
			for _, k := range []string{"1", "b", "2", "3", "down", "enter", "right", "f", "end", "esc", "j", "esc", "b"} {
				referenceKey(t, &m, k)
				v := m.View()
				if strings.Contains(v, "\x1b[2J") || lip.Width(v) != m.width || lip.Height(v) != m.height {
					t.Fatalf("unsafe render at %v after %s", wh, k)
				}
				if profile == termenv.TrueColor && !strings.Contains(v, "48;2;16;25;42") {
					t.Fatal("missing navy canvas")
				}
				if profile == termenv.Ascii && v != ansi.Strip(v) {
					t.Fatal("unexpected ANSI in uncolored output")
				}
			}
		}
	}
}

func TestChoiceNeverChangesReceiverScope(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}} {
		m := reference(t)
		m.width, m.height = size[0], size[1]
		m.key("u")
		m.key("down")
		old := m.snap.Peers[0]
		m.key("right")
		if !strings.Contains(ansi.Strip(m.View()), "Older peer") {
			t.Fatal("missing explanation for incompatible host")
		}
		m.key("esc")
		m.snap.Peers[0].Destinations = true
		m.key("right")
		book := dm.DestinationBook{Entries: []dm.Destination{{ID: "d", Label: "Media", Available: true, Revision: 3}}}
		m.receivedOptions(optionsResult{seq: m.optionSeq - 1, book: book})
		if !m.options.loading {
			t.Fatal("stale response used")
		}
		m.receivedOptions(optionsResult{seq: m.optionSeq, book: book})
		m.key("down")
		m.key("enter")
		if m.draft[old.ID].ID != "d" || len(m.targetDraft) != 0 {
			t.Fatal("choice changed recipients")
		}
		m.key("enter")
		req := m.request("https://example.test/new")
		if len(req.Peers) != 0 || req.Destinations[old.ID].Revision != 3 {
			t.Fatal(req)
		}
		m.submit([]dm.Request{req})
		if view := m.View(); lip.Width(view) != m.width || lip.Height(view) != m.height || !strings.Contains(ansi.Strip(view), "Media") {
			t.Fatal("review size or missing location", view)
		}
		m.key("esc")
		m.key("u")
		m.key("down")
		m.key("down")
		m.key(" ")
		m.key("enter")
		req = m.request("https://example.test/new")
		if len(req.Peers) != 1 || len(req.Destinations) > 0 {
			t.Fatal("included excluded destination", req)
		}
	}
}

func TestOnlyOriginAdvertisesExternalSupplier(t *testing.T) {
	m := reference(t)
	m.width, m.height = 80, 24
	m.key("3")
	for _, tc := range []struct{ parent, want string }{{"", "No supplier"}, {"not-yet-seen", "GoSync peer"}, {"MacBook Pro", "MacBook Pro"}} {
		s := m.snap
		s.Jobs[0].Progress[1].Parent = tc.parent
		m.refresh(s)
		m.deviceID = "Studio"
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "Studio   ←   "+tc.want) || strings.Contains(view, "←   HTTPS") {
			t.Fatalf("receiver misreported supplier\n%s", view)
		}
	}
	m.deviceID = m.snap.Device.ID
	if !strings.Contains(ansi.Strip(m.View()), "MacBook Pro   ←   HTTPS") {
		t.Fatal("origin lost its external source")
	}
}

func TestJobHintsMatchActionAndFit(t *testing.T) {
	m := reference(t)
	m.width, m.height = 72, 20
	m.key("j")
	for state, want := range map[string]string{
		dm.Complete: "m Move  x Forget", dm.Running: "p Pause  m Move  c Cancel",
		dm.Offered: "a Accept  m Folder  c Decline", dm.Canceled: "x Forget",
		dm.Failed: "r Retry  m Move", dm.NeedsDestination: "r Retry  c Cancel", dm.Paused: "p Resume",
	} {
		m.snap.Jobs[0].State = state
		hints := ansi.Strip(m.footer())
		if !strings.Contains(hints, want) || ansi.StringWidth(hints) > m.width {
			t.Fatalf("wrong controls for %s: %s", state, hints)
		}
	}
}

func TestCompactReceiverHintsStayComplete(t *testing.T) {
	m := reference(t)
	m.key("3")
	m.key("down")
	for width := 72; width <= 96; width++ {
		m.width = width
		for _, state := range []string{dm.Running, dm.Paused, dm.Failed} {
			m.snap.Jobs[0].State = state
			for _, detail := range []bool{false, true} {
				m.detail = detail
				row := ansi.Strip(m.footer())
				if strings.Contains(row, "…") || ansi.StringWidth(row) > width ||
					!strings.Contains(row, "m Request move") || !strings.Contains(row, "Tab Search") ||
					!strings.Contains(row, " ? Help") {
					t.Fatalf("%d columns, %s, detail %t: %q", width, state, detail, row)
				}
			}
		}
	}
}

func TestTransferHintsRetainActionsWithHistory(t *testing.T) {
	m := reference(t)
	m.snap.Jobs = append(m.snap.Jobs, dm.Job{ID: "past", State: dm.Complete})
	m.key("3")
	for _, selected := range []string{"local", "receiver"} {
		move := "m Move"
		if selected == "receiver" {
			m.key("down")
			move = "m Request move"
		}
		for width := 72; width <= 120; width++ {
			m.width = width
			for state, action := range map[string]string{
				dm.Running: "p Pause", dm.Waiting: "p Pause", dm.Paused: "p Resume",
				dm.Failed: "r Retry", dm.NeedsFolder: "r Retry",
			} {
				m.snap.Jobs[0].State = state
				for _, detail := range []bool{false, true} {
					m.detail = detail
					row := ansi.Strip(m.footer())
					if strings.Contains(row, "…") || ansi.StringWidth(row) > width {
						t.Fatalf("%d columns, %s: truncated controls %q", width, state, row)
					}
					for _, label := range []string{action, move, "j Jobs", "Tab Search", "? Help"} {
						if !strings.Contains(row, label) {
							t.Fatalf("%d columns, %s, %s, detail %t: missing %q in %q", width, selected, state, detail, label, row)
						}
					}
				}
			}
		}
		m.detail = false
	}
}
