package tui

import (
	"strings"
	"testing"

	sessions "github.com/TypeTerrors/go_sync/internal/sessionmodel"
	"github.com/TypeTerrors/go_sync/internal/version"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestVersionIsPinnedAtBottomRightAcrossPagesAndResize(t *testing.T) {
	const tag = "v_123456.6b0cfffc"
	for _, size := range [][2]int{{80, 26}, {48, 20}, {32, 12}, {120, 40}} {
		for _, page := range []page{homePage, folderPage, peersPage, reviewPage, detailPage, confirmPage} {
			m, _ := testModel()
			m.buildVersion, m.page = tag, page
			m.currentID = "job"
			m.value.Sessions = []sessions.Session{{ID: "job", State: "watching", Role: "send", Error: strings.Repeat("details ", 200)}}
			m, _ = apply(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for _, scroll := range []int{0, 50} {
				m.scroll = scroll
				lines := strings.Split(ansi.Strip(m.View()), "\n")
				if len(lines) != size[1] {
					t.Fatalf("%dx%d page %d: got %d rows", size[0], size[1], page, len(lines))
				}
				for _, line := range lines {
					if ansi.StringWidth(line) > size[0] {
						t.Fatalf("terminal overflow: %q", line)
					}
				}
				footer := lines[len(lines)-2]
				if !strings.HasSuffix(footer, tag+"  ") || ansi.StringWidth(footer) != size[0] {
					t.Fatalf("version is not bottom-right: %q", footer)
				}
			}
		}
	}
}

func TestTUIUsesExecutableVersionAndKeepsScrollingHints(t *testing.T) {
	m, _ := testModel()
	if m.buildVersion != version.Label() {
		t.Fatal("TUI version differs from executable")
	}
	if footer := versionFooter(44, "PgUp/PgDn · 1–15/200", "v_123456.6b0cfffc"); !strings.Contains(footer, "PgUp/PgDn") || ansi.StringWidth(footer) != 44 {
		t.Fatal(footer)
	}
	if footer := versionFooter(20, "", strings.Repeat("tag", 20)); ansi.StringWidth(footer) != 20 || !strings.HasSuffix(footer, "…") {
		t.Fatal("oversized build label overflows", footer)
	}
}
