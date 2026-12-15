package cascade

import (
	"context"
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
	lip "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func profileOptions(t *testing.T) SetupOptions {
	t.Helper()
	solo := SavedProfile{Selection: peerprofile.Selection{Profile: "/local"}, Preset: Solo, Trust: "Sharing off", Default: true}
	lan := SavedProfile{Selection: peerprofile.Selection{Profile: "/second"}, ID: strings.Repeat("a", 32),
		Preset: Cascade, Trust: OpenLAN, Receive: "automatic", Folder: "/media/Incoming"}
	return SetupOptions{
		Existing: true,
		Profiles: func() ([]SavedProfile, error) { return []SavedProfile{solo, lan}, nil },
		Apply: func(_ context.Context, plan SetupPlan) (SetupResult, error) {
			if plan.Preset != Cascade || plan.Trust != OpenLAN {
				t.Fatal("unexpected draft")
			}
			return SetupResult{Selection: lan.Selection, Saved: &lan}, nil
		},
	}
}

func TestWizardOfferSwitchOnlyAfterSaving(t *testing.T) {
	for _, embedded := range []bool{false, true} {
		for _, key := range []string{"esc", "enter", "o"} {
			w := newWizard(t.Context(), profileOptions(t), embedded)
			w.width, w.height = 72, 20
			wizardKey(w, "2")
			wizardKey(w, "enter")
			if !strings.Contains(w.View(), "Apply Open LAN") || w.switchTo != nil {
				t.Fatal("missing explicit review")
			}
			_, cmd := w.Update(wizardKey(w, "a")())
			v := ansi.Strip(w.View())
			if cmd != nil || w.switchTo != nil || !strings.Contains(v, "Use Cascade now") ||
				!strings.Contains(v, "Use now & make default") || !strings.Contains(v, "Keep current") ||
				strings.Contains(v, "--profile") {
				t.Fatal("saving should offer a switch without changing profiles", v)
			}
			wizardKey(w, "c")
			if !strings.Contains(w.View(), "--profile") {
				t.Fatal("missing optional command")
			}
			w.Update(tea.WindowSizeMsg{Width: 60, Height: 16})
			if wizardKey(w, "enter") != nil || w.switchTo != nil {
				t.Fatal("invisible confirmation accepted")
			}
			w.Update(tea.WindowSizeMsg{Width: 72, Height: 20})
			cmd = wizardKey(w, key)
			if embedded && key == "o" {
				if cmd != nil || w.switchTo != nil {
					t.Fatal("unexpected shortcut in Settings")
				}
				continue
			}
			expectQuit(t, cmd)
			if (key == "enter") != (w.switchTo != nil) || w.canceled != (key == "esc") {
				t.Fatalf("unexpected result for %q", key)
			}
		}
	}
}

func TestWizardSavedProfilesReview(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}} {
		w := newWizard(t.Context(), profileOptions(t), false)
		w.width, w.height = size[0], size[1]
		wizardKey(w, "p")
		v := ansi.Strip(w.View())
		for _, label := range []string{"Solo", "Default", "Cascade", "Open LAN", "Incoming", "ID aaaaaaaa"} {
			if !strings.Contains(v, label) {
				t.Fatalf("missing %q in %s", label, v)
			}
		}
		wizardKey(w, "up")
		if wizardKey(w, "a") != nil || w.switchTo != nil {
			t.Fatal("skipped review")
		}
		wizardKey(w, "enter")
		v = ansi.Strip(w.View())
		if lip.Width(v) != w.width || lip.Height(v) != w.height || !strings.Contains(v, "automatically accept files") ||
			!strings.Contains(v, "anyone on these LANs") || !strings.Contains(v, "Use now & make default") {
			t.Fatal("missing trust warning or action", v)
		}
		wizardKey(w, "esc")
		if w.switchTo != nil || w.review || w.choice != 1 {
			t.Fatal("back changed the selection")
		}
		wizardKey(w, "enter")
		expectQuit(t, wizardKey(w, "a"))
		if w.switchTo == nil || w.switchTo.Profile != "/second" {
			t.Fatal("did not return the reviewed peer")
		}
	}
}

func TestWizardSwitchChecksPendingTransfers(t *testing.T) {
	m := reference(t)
	m.snap.Role = peerprofile.Interactive
	m.client = &exitClient{report: dm.ExitReport{Unfinished: 1}}
	m.page = pageSettings
	for _, key := range []tea.KeyType{tea.KeyEsc, tea.KeyEnter, tea.KeyDown} {
		m.wizard = newWizard(t.Context(), profileOptions(t), true)
		m.wizard.openProfiles()
		pressMenuKey(t, &m, tea.KeyDown, tea.KeyEnter)
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
		m = next.(model)
		if applyExit(t, &m, cmd) != nil || !strings.Contains(m.View(), "Pause here and switch to Cascade") {
			t.Fatal("switch bypassed exit warning")
		}
		pressMenuKey(t, &m, key)
		if key == tea.KeyDown {
			expectQuit(t, pressMenuKey(t, &m, tea.KeyEnter))
			if m.switchTo == nil || m.switchTo.Profile != "/second" {
				t.Fatal("confirmed switch was lost")
			}
		} else if m.switchTo != nil || m.exit != nil {
			t.Fatal("declined switch would be applied on a later exit")
		}
	}
}

func TestWizardOnlyExplicitlyStopsAnIdlePeer(t *testing.T) {
	for _, embedded := range []bool{false, true} {
		for _, saved := range []bool{false, true} {
			w := newWizard(t.Context(), profileOptions(t), embedded)
			w.width, w.height = 72, 20
			previous := RunningPeer{ID: "ab12345678", Profile: "/local", PID: 45}
			if saved {
				w.openProfiles()
				w.profiles[1].Current = previous
				wizardKey(w, "down")
				wizardKey(w, "enter")
			} else {
				wizardKey(w, "2")
				wizardKey(w, "enter")
				w.Update(wizardKey(w, "a")())
				w.result.Saved.Current = previous
			}
			v := ansi.Strip(w.View())
			if !strings.Contains(v, "Stop & switch") || !strings.Contains(v, previous.ID[:8]) ||
				lip.Width(v) != w.width || lip.Height(v) != w.height {
				t.Fatal("missing or clipped confirmation", v)
			}
			for _, key := range []string{"a", "enter", "o"} {
				if wizardKey(w, key) != nil || w.switchTo != nil {
					t.Fatal("switched without explicit stop confirmation", key)
				}
			}
			w.Update(tea.WindowSizeMsg{Width: 65, Height: 16})
			if wizardKey(w, "s") != nil || w.switchTo != nil {
				t.Fatal("accepted invisible stop confirmation")
			}
			w.Update(tea.WindowSizeMsg{Width: 72, Height: 20})
			expectQuit(t, wizardKey(w, "s"))
			if w.switchTo == nil || !w.switchTo.StopCurrent || w.switchTo.Current != previous {
				t.Fatal("missing reviewed process")
			}
		}
	}
}
