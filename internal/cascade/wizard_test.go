package cascade

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
	lip "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func wizardKey(w *wizard, key string) tea.Cmd {
	typ, ok := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "down": tea.KeyDown, "up": tea.KeyUp, "left": tea.KeyLeft, "right": tea.KeyRight, " ": tea.KeySpace, "ctrl+c": tea.KeyCtrlC}[key]
	msg := tea.KeyMsg{Type: typ}
	if !ok {
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	_, cmd := w.Update(msg)
	return cmd
}

func TestSetupWizardPreview(t *testing.T) {
	t.Setenv("GOSYNC_REDUCED_MOTION", "1")
	w := newWizard(t.Context(), SetupOptions{}, false)
	if w.Init() != nil {
		t.Fatal("animation despite reduced motion")
	}
	for _, size := range [][2]int{{72, 20}, {80, 24}, {96, 28}, {112, 32}} {
		w.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, test := range []struct {
			key    string
			labels []string
		}{
			{"1", []string{"Use this computer only", "Save to", "No GoSync sharing"}},
			{"2", []string{"Origin for this download", "NAS → Movies", "Mini → TV", "Named LAN", "Send only", "Verified chunks"}},
			{"3", []string{"Folder ID", "Deletions sync too", "Sync folder", "Create a group"}},
		} {
			wizardKey(w, test.key)
			view := w.View()
			if lip.Width(view) != size[0] || lip.Height(view) != size[1] {
				t.Fatal("incorrect dimensions", view)
			}
			for _, name := range append(test.labels, "Solo", "Cascade", "Folder Sync", "Previous", "Next", "Review", "Cancel", "│") {
				if !strings.Contains(ansi.Strip(view), name) {
					t.Fatalf("missing %s at %v\n%s", name, size, view)
				}
			}
			w.Update(setupTick{w})
			if w.View() != view {
				t.Fatal("static picture changed")
			}
		}
	}
	wizardKey(w, "left")
	if w.plan().Preset != Cascade {
		t.Fatal("previous did not select Cascade")
	}
	for _, hint := range []string{"Skip incoming copies", "service stays on", "service stays on"} {
		if !strings.Contains(ansi.Strip(w.View()), hint) {
			t.Fatal("wrong help for the selected role", w.View())
		}
		wizardKey(w, " ")
	}
	wizardKey(w, "enter")
	if w.review || !strings.Contains(w.View(), "private phrase") {
		t.Fatal("empty phrase permitted")
	}
	if wizardKey(w, "m") == nil {
		t.Fatal("no animation timer")
	}
	before := w.View()
	w.Update(setupTick{w})
	if w.View() == before {
		t.Fatal("diagram did not move")
	}
	wizardKey(w, "right")
	if w.plan().Preset != FolderSync {
		t.Fatal("Next did not select Folder Sync")
	}
}

func TestSetupWizardApplyBoundary(t *testing.T) {
	calls := 0
	opts := SetupOptions{Apply: func(_ context.Context, d SetupPlan) (SetupResult, error) {
		calls++
		if d.Preset != Cascade || d.Trust != NamedLAN || d.Phrase != "synthetic-input" {
			t.Fatal("wrong draft")
		}
		if calls == 1 {
			return SetupResult{}, errors.New("unavailable folder")
		}
		return SetupResult{Selection: peerprofile.Selection{Profile: "/example/profile"}}, nil
	}}
	w := newWizard(t.Context(), opts, false)
	for _, key := range []string{"2", "down", "down", " ", "synthetic-input", "enter", "enter", "enter", "esc", "1", "2", "enter"} {
		wizardKey(w, key)
		if strings.Contains(w.View(), "synthetic-input") {
			t.Fatal("secret visible")
		}
	}
	if !w.review || !strings.Contains(w.View(), "Apply") || calls > 0 {
		t.Fatal("preview had side effects")
	}
	w.Update(tea.WindowSizeMsg{Width: 60, Height: 15})
	if wizardKey(w, "a") != nil {
		t.Fatal("applied when review was invisible")
	}
	w.Update(tea.WindowSizeMsg{Width: 92, Height: 27})
	cmd := wizardKey(w, "a")
	if !w.saving || wizardKey(w, "a") != nil {
		t.Fatal("duplicate save")
	}
	w.Update(cmd())
	if calls != 1 || w.done || !strings.Contains(w.View(), "unavailable folder") {
		t.Fatal("failed write appeared successful")
	}
	wizardKey(w, "enter")
	_, exit := w.Update(wizardKey(w, "a")())
	if calls != 2 || !w.done || exit == nil || w.plan().Phrase != "" {
		t.Fatal("failed retry")
	}
}

func TestSetupWizardKeepsRunningPeer(t *testing.T) {
	m := reference(t)
	m.setupOptions = SetupOptions{Existing: true, Apply: func(context.Context, SetupPlan) (SetupResult, error) {
		return SetupResult{Selection: peerprofile.Selection{Profile: "/example/new"}}, nil
	}}
	m.page = pageSettings
	m.settingsRow = settingSetup
	pressMenuKey(t, &m, tea.KeyEnter)
	if m.wizard == nil {
		t.Fatal("missing menu wizard")
	}
	pressMenuKey(t, &m, tea.KeyEnter, tea.KeyEsc, tea.KeyEsc)
	if m.wizard != nil || m.page != pageSettings {
		t.Fatal("cancel should return to Settings")
	}
	pressMenuKey(t, &m, tea.KeyEnter, tea.KeyEnter)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	next, cmd = next.Update(cmd())
	if cmd != nil || !strings.Contains(next.View(), "previous profile") {
		t.Fatal("new profile should not switch the live terminal")
	}
	next, cmd = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || next.(model).wizard != nil || next.(model).page != pageSettings {
		t.Fatal("closing setup quit the live application")
	}
}

func TestWizardSavedCommand(t *testing.T) {
	t.Setenv("HOME", "/home/device name")
	path := "/home/device name/Library/Application Support/GoSync/profile-123"
	if got := setupArgument(path); got != `"$HOME"/'Library/Application Support/GoSync/profile-123'` {
		t.Fatal(got)
	}
	if got := setupArgument("/other/Studio's Files"); got != `'/other/Studio'\''s Files'` {
		t.Fatal(got)
	}
	w := newWizard(t.Context(), SetupOptions{Existing: true}, true)
	w.width, w.height, w.done = 72, 20, true
	w.result.Profile = path
	if v := ansi.Strip(w.View()); !strings.Contains(v, `--profile \`) || !strings.Contains(v, setupArgument(path)) {
		t.Fatal("saved command split within a shell argument", v)
	}
}
