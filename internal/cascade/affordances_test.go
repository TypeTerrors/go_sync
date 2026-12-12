package cascade

import (
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/charmbracelet/x/ansi"
)

func TestMenuAndSearchHintsFollowFocus(t *testing.T) {
	for _, width := range []int{72, 80, 96, 120} {
		m := reference(t)
		m.width, m.height, m.snap.LAN = width, 20, "named"
		menuColumn := -1
		check := func(expect string) string {
			t.Helper()
			view := ansi.Strip(m.View())
			lines := strings.Split(view, "\n")
			head, foot := lines[0], lines[len(lines)-1]
			column := strings.Index(head, "F2 Menu")
			if column < 0 || menuColumn >= 0 && column != menuColumn || strings.Count(view, "F2 Menu") != 1 {
				t.Fatalf("missing or moving menu at width %d: %q", width, head)
			}
			menuColumn = column
			if !strings.Contains(head, "Named LAN · 3 peers") || strings.ContainsAny(head+foot, "…") ||
				!strings.Contains(foot, expect) {
				t.Fatalf("wrong cues at width %d: %q / %q, want %q", width, head, foot, expect)
			}
			return head
		}
		m.input.Focus()
		m.input.Reset()
		if head := check("Enter Browse"); strings.Contains(head, "3 Transfers") {
			t.Fatalf("editing a query advertises a digit shortcut: %s", head)
		}
		m.input.SetValue("season 3")
		check("Enter Search")
		m.input.SetValue("https://example.org/season3")
		check("Enter Add")
		m.input.Blur()
		if head := check("Enter Details"); !strings.Contains(head, "3 Transfers") {
			t.Fatalf("missing navigation shortcut: %s", head)
		}
		check("d Download")
		m.key("tab")
		check("Enter Expand")
		m.key("enter")
		check("Enter Inspect")
		for _, state := range []string{dm.Offered, dm.NeedsDestination, dm.Failed, dm.Complete} {
			m.snap.Jobs[0].State = state
			check("? Help")
		}
	}
}

func TestEmptyResultsExplainHowToType(t *testing.T) {
	m := reference(t)
	m.filtered, m.submitted, m.query = nil, false, ""
	m.input.Reset()
	if !strings.Contains(ansi.Strip(m.View()), "Press / to type") {
		t.Fatal("empty results did not explain how to focus the search field")
	}
	m.key("/")
	if !strings.Contains(ansi.Strip(m.View()), "Type to search") {
		t.Fatal("focused field still asks the user to press a shortcut")
	}
	m.input.SetValue("a title")
	if !strings.Contains(ansi.Strip(m.View()), "Press Enter to search") {
		t.Fatal("typed query should describe a search")
	}
	m.input.SetValue("https://example.org/movie")
	if !strings.Contains(ansi.Strip(m.View()), "Press Enter to start the download") {
		t.Fatal("pasted link should describe a download")
	}
}

func TestUnchangedSourcesKeepSearchAndMarks(t *testing.T) {
	m := reference(t)
	m.row = 3
	id := m.selection().ID()
	m.marked[id] = true
	for _, keys := range [][]string{{}, {" ", " "}, {" ", "a"}} {
		m.openSources()
		for _, key := range keys {
			m.sourceKey(key)
		}
		if cmd := m.sourceKey("enter"); cmd != nil || m.disabled != nil || !m.marked[id] || m.selection().ID() != id {
			t.Fatalf("applying unchanged sources reset the selection after %q", keys)
		}
	}
}
