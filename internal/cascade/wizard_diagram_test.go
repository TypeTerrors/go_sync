package cascade

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestWizardDiagramFitsPane(t *testing.T) {
	w := newWizard(t.Context(), SetupOptions{}, false)
	w.static = false
	for tab := range presetNames {
		w.tab = tab
		for _, width := range []int{29, 33, 36, 44, 53, 67, 80} {
			if width < 33 && w.plan().Preset != Cascade {
				continue // Only Cascade gives extra columns to the choices.
			}
			for height := 12; height <= 26; height++ {
				w.frame = height % diagramFrames
				rows := w.diagram(width, height)
				if len(rows) != height {
					t.Fatal("diagram changed the height of the wizard")
				}
				for _, line := range rows {
					if ansi.StringWidth(line) > width || strings.Contains(line, "…") {
						t.Fatalf("%s overflow at %d × %d: %q", w.plan().Preset, width, height, ansi.Strip(line))
					}
				}
				view := ansi.Strip(strings.Join(rows, "\n"))
				if !strings.Contains(view, "This computer") || !strings.Contains(view, "Example") {
					t.Fatalf("missing context\n%s", view)
				}
				switch w.plan().Preset {
				case Solo:
					if strings.Count(view, "▼") != 1 || strings.Contains(view, "Laptop") {
						t.Fatal("Solo must end at this computer", view)
					}
				case Cascade:
					if strings.Count(view, "▼") != 2 || !strings.Contains(view, "Laptop") || !strings.Contains(view, "Desktop PC") {
						t.Fatal("expected two distinct destinations", view)
					}
				case FolderSync:
					if !strings.Contains(view, "▲") || !strings.Contains(view, "▼") || !strings.Contains(view, "Deletions sync too.") {
						t.Fatal("two-way sync or deletion warning missing", view)
					}
				}
			}
		}
	}
}

func TestWizardCascadeProgress(t *testing.T) {
	w := newWizard(t.Context(), SetupOptions{}, false)
	wizardKey(w, "2")
	w.static = false
	percent := regexp.MustCompile(`(\d+)%`)
	var previous [3]int
	concurrent := false
	for frame := range diagramFrames {
		w.frame = frame
		view := ansi.Strip(strings.Join(w.diagram(44, 20), "\n"))
		meters := percent.FindAllStringSubmatch(view, -1)
		if strings.Count(view, "Guide.pdf") != 3 || len(meters) != 3 {
			t.Fatal("each computer should show the same file and its own progress", view)
		}
		var pct [3]int
		for i, match := range meters {
			pct[i], _ = strconv.Atoi(match[1])
			if pct[i] < previous[i] || pct[i] > pct[0] || pct[i] > 100 {
				t.Fatal("impossible transfer", frame, pct)
			}
		}
		concurrent = concurrent || pct[0] < 100 && pct[1] > 0 && pct[2] > 0
		if pct[2] == 100 && strings.Contains(view, "●") {
			t.Fatal("all three copies are complete but the diagram still shows data moving")
		}
		previous = pct
	}
	if !concurrent || previous != [3]int{100, 100, 100} {
		t.Fatal("copies must start during the download and finish")
	}
}

func TestWizardFolderChangesTravelBothWays(t *testing.T) {
	w := newWizard(t.Context(), SetupOptions{}, false)
	wizardKey(w, "3")
	w.static = false
	for i, stage := range []struct{ action, before, after string }{
		{"Created", "No files", "Notes.txt  ·  1 line"},
		{"Edited", "Notes.txt  ·  1 line", "Notes.txt  ·  2 lines"},
		{"Renamed", "Notes.txt  ·  2 lines", "Plan.txt  ·  2 lines"},
		{"Deleted", "Plan.txt  ·  2 lines", "No files"},
	} {
		w.frame = i * changeFrames
		local, remote, action := w.folderExample()
		if i%2 == 1 {
			local, remote = remote, local
		}
		if action != stage.action || local != stage.after || remote != stage.before {
			t.Fatal("wrong change or direction", action, local, remote)
		}
		w.frame += changeFrames / 2
		view := ansi.Strip(strings.Join(w.diagram(44, 20), "\n"))
		if strings.Count(view, stage.after) != 2 || !strings.Contains(view, stage.action) {
			t.Fatal("change did not reach the other computer", view)
		}
	}
}
