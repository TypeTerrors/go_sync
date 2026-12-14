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
			{"1", []string{"Use this computer only", "Save to", "Download link", "Guide.pdf", "This computer", "One local copy"}},
			{"2", []string{"This computer", "Laptop", "Desktop PC", "Each computer keeps a copy.", "Guide.pdf",
				"Who can participate?", "● Everyone on my LAN (automatic)", "○ Computers with a shared password", "(advanced)", "○ YOLO · password + peer controls",
				"How should this computer behave?", "● Send and receive automatically", "○ Send only", "○ Ask before receiving"}},
			{"3", []string{"Folder ID", "Deletions sync too", "Sync folder", "Create a group", "Another computer", "Both ways"}},
		} {
			wizardKey(w, test.key)
			view := w.View()
			if lip.Width(view) != size[0] || lip.Height(view) != size[1] {
				t.Fatal("incorrect dimensions", view)
			}
			for _, name := range append(test.labels, "Solo", "Cascade", "Folder Sync", "Previous", "Next", "Review", "Cancel", "HOW FILES MOVE", "│") {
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
	wizardKey(w, "down")
	wizardKey(w, " ")
	wizardKey(w, "enter")
	if w.review || !strings.Contains(w.View(), "Set a shared password") || w.fields()[w.row].name != "Password" {
		t.Fatal("empty password permitted")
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

func TestWizardCascadeReviewAndRoles(t *testing.T) {
	// Exercise Apply with an inert callback. No host or LAN is started.
	for _, tc := range []struct {
		steps               int
		mode, label, notice string
	}{
		{0, "automatic", "Send and receive automatically", "automatically accept files"},
		{5, "", "Send only", "skips incoming jobs"},
		{6, "manual", "Ask before receiving", "You approve each job"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			calls := 0
			w := newWizard(t.Context(), SetupOptions{Apply: func(_ context.Context, p SetupPlan) (SetupResult, error) {
				calls++
				if p.Preset != Cascade || p.Trust != OpenLAN || p.Receive != tc.mode || p.Identity != "" || p.Phrase != "" {
					t.Fatal("wrong Cascade draft")
				}
				return SetupResult{}, nil
			}}, false)
			w.Update(tea.WindowSizeMsg{Width: 72, Height: 20})
			if w.plan().Preset != Solo {
				t.Fatal("setup must start on Solo")
			}
			wizardKey(w, "2")
			for range tc.steps {
				wizardKey(w, "down")
			}
			if w.plan().Receive != "automatic" || wizardKey(w, "a") != nil {
				t.Fatal("moving focus changed the policy or applied without review")
			}
			if tc.steps != 0 {
				wizardKey(w, " ")
			}
			wizardKey(w, "enter")
			view := ansi.Strip(w.View())
			for _, label := range []string{"Review setup", "Apply Open LAN", "trust every connected network", "Everyone on my LAN", tc.label, tc.notice, "No login"} {
				if !strings.Contains(view, label) {
					t.Fatalf("missing %s in review\n%s", label, view)
				}
			}
			if strings.Contains(view, "after the terminal closes") != (tc.mode != "") || strings.Contains(view, "password") {
				t.Fatal("wrong role or trust notice", view)
			}
			wizardKey(w, "enter")
			wizardKey(w, "esc")
			if calls != 0 || w.saving || w.review || w.plan().Receive != tc.mode {
				t.Fatal("review/back changed the draft or started a service")
			}
			wizardKey(w, "enter")
			cmd := wizardKey(w, "a")
			if cmd == nil {
				t.Fatal("Apply did not submit")
			}
			w.Update(cmd())
			if calls != 1 || !w.done {
				t.Fatal("Apply did not finish")
			}
		})
	}
}

func TestWizardCascadeSwitchGroups(t *testing.T) {
	w := newWizard(t.Context(), SetupOptions{}, false)
	send := func(keys ...string) {
		for _, key := range keys {
			wizardKey(w, key)
		}
	}
	send("2", "up", "up", " ", "2", "down", "enter")
	if w.review || w.plan().Trust != NamedLAN || w.plan().Receive != "manual" {
		t.Fatal("Enter on a new answer must select it before review")
	}
	send("down", "down", "down", " ", "synthetic-password", "enter", "3", "2", "enter")
	if !w.review || w.plan().Trust != NamedLAN || strings.Contains(w.View(), "synthetic-password") {
		t.Fatal("lost private selection or revealed password after comparing presets")
	}
	send("esc", "down", " ", "down", "down", " ")
	if w.plan().Trust != JoinGroup || w.plan().Phrase != "" || w.plan().Receive != "manual" {
		t.Fatal("stale secret or role change")
	}
	send("enter")
	if w.review || w.problem == "" || w.fields()[w.row].name != "Invitation" {
		t.Fatal("missing invitation accepted")
	}
	send(" ", "~/Invitation", "enter")
	// Cover every layout breakpoint with the two extra fields visible.
	for height := 20; height <= 28; height++ {
		for _, width := range []int{72, 80, 95, 96, 112} {
			w.Update(tea.WindowSizeMsg{Width: width, Height: height})
			view := ansi.Strip(w.View())
			for _, label := range []string{"Join a group", "~/Invitation", "● Ask before receiving", "Save to", "Each computer keeps a copy.", "Review"} {
				if !strings.Contains(view, label) {
					t.Fatalf("missing %s at %d × %d\n%s", label, width, height, view)
				}
			}
		}
	}
	send("1", "2", " ", "enter")
	if !w.review || w.plan().Trust != JoinGroup || !strings.Contains(w.View(), "~/Invitation") {
		t.Fatal("reselecting invitations reset the join")
	}
	send("esc", "up", "up", " ", "enter")
	if !w.review || w.plan().Trust != OpenLAN || w.plan().Identity != "" || w.plan().Receive != "manual" || strings.Contains(w.View(), "~/Invitation") {
		t.Fatal("switching back to Open LAN retained private details or changed the role")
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
	for _, key := range []string{"2", "down", " ", "down", "down", "down", " ", "synthetic-input", "enter", "enter", "enter", "esc", "1", "2", "enter"} {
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
