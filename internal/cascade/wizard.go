package cascade

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	Solo        = "Solo"
	Cascade     = "Cascade"
	FolderSync  = "Folder Sync"
	OpenLAN     = "Open LAN"
	NamedLAN    = "Named LAN"
	YOLO        = "YOLO"
	CreateGroup = "Create a group"
	JoinGroup   = "Join a group"

	participants = "Who can participate?"
	behavior     = "How should this computer behave?"
)

var presetNames = [...]string{Solo, Cascade, FolderSync}

// SetupPlan is a volatile draft. Only Apply can persist a profile. Never
// serialize the draft or pass its phrase to a command line.
type SetupPlan struct {
	Preset, Folder, Trust, Identity, FolderID string
	Phrase                                    string `json:"-"`
	// Empty starts a temporary sender. A service can also originate downloads.
	Receive string
}

type SetupResult struct {
	peerprofile.Selection
	Authority string
	// Saved is available after creating an extra downloads profile. Configure
	// returns it only when the user explicitly asks to make it the default.
	Saved *SavedProfile
}

type SetupOptions struct {
	Existing bool
	Apply    func(context.Context, SetupPlan) (SetupResult, error)
	Profiles func() ([]SavedProfile, error)
}

type field struct {
	name, value, hint string
}

func (f field) choice() bool { return f.name == participants || f.name == behavior }

// Each answer is a focusable row. Moving the cursor never changes who can
// receive a download. Create and Join share the invitation answer.
func (f field) selected(p *SetupPlan) bool {
	switch f.name {
	case participants:
		return p.Trust == f.value || f.value == CreateGroup && p.Trust == JoinGroup
	case behavior:
		return p.Receive == f.value
	}
	return true
}

type wizard struct {
	ctx                                                       context.Context
	options                                                   SetupOptions
	ticking, embedded, static, review, saving, done, canceled bool
	width, height, tab, row, frame, scroll                    int
	plans                                                     [3]SetupPlan
	edit                                                      *textinput.Model
	problem                                                   string
	result                                                    SetupResult
	profiles                                                  []SavedProfile
	direct                                                    bool
	choice                                                    int
	switchTo                                                  *SavedProfile
	showCommand                                               bool
}

type setupTick struct{ w *wizard }
type setupSaved struct {
	w         *wizard
	selection SetupResult
	err       error
}

func newWizard(ctx context.Context, opts SetupOptions, embedded bool) *wizard {
	return &wizard{
		ctx: ctx, options: opts, embedded: embedded,
		width: 92, height: 27, static: os.Getenv("GOSYNC_REDUCED_MOTION") == "1" || os.Getenv("TERM") == "dumb",
		plans: [3]SetupPlan{
			{Preset: Solo, Folder: "~/Downloads/GoSync"},
			{Preset: Cascade, Folder: "~/Downloads/GoSync", Trust: OpenLAN, Receive: "automatic"},
			{Preset: FolderSync, Trust: CreateGroup, FolderID: "workspace"},
		},
	}
}

func (w *wizard) plan() *SetupPlan { return &w.plans[w.tab] }

func (w *wizard) fields() []field {
	p := w.plan()
	switch p.Preset {
	case Solo:
		return []field{{"Save to", p.Folder, "Choose a folder on this computer for your downloads."}}
	case Cascade:
		rows := []field{
			{participants, OpenLAN, "Open LAN needs no invitation. Trust every connected LAN."},
			{participants, NamedLAN, "Named LAN uses the same strong password on each computer."},
			{participants, CreateGroup, "Create a private group or join with your own invitation."},
			{participants, YOLO, "Anyone with the YOLO password can change your inbox and receiving mode."},
		}
		switch p.Trust {
		case NamedLAN, YOLO:
			secret := "Set a password"
			if p.Phrase != "" {
				secret = "••••••••  ·  set"
			}
			hint := "Use the same secret as the --network - prompt."
			if p.Trust == YOLO {
				hint = "Use the same long, unique password on every YOLO computer."
			}
			rows = append(rows, field{"Password", secret, hint})
		case CreateGroup, JoinGroup:
			rows = append(rows, field{"Group", p.Trust, "Create on one computer. Join on each additional computer."})
			if p.Trust == JoinGroup {
				rows = append(rows, field{"Invitation", p.Identity, "Use the identity directory issued to this computer."})
			}
		}
		saveHint := "Save downloads and incoming copies in this folder."
		if p.Trust == YOLO {
			return append(rows,
				field{behavior, "automatic", "Every YOLO computer can send and receive in the background."},
				field{"Save to", p.Folder, saveHint})
		}
		if p.Receive == "" {
			saveHint = "Save downloads here. This computer skips incoming copies."
		}
		return append(rows,
			field{behavior, "automatic", "A service accepts copies even after the terminal closes."},
			field{behavior, "", "Send while this terminal is open. Skip incoming copies."},
			field{behavior, "manual", "A service waits for your approval before receiving each job."},
			field{"Save to", p.Folder, saveHint})
	default:
		rows := []field{{"Group", p.Trust, "Create a private group or join with your own identity."},
			{"Sync folder", p.Folder, "Choose a dedicated folder outside private state."},
			{"Folder ID", p.FolderID, "Use the same public folder ID on every peer."}}
		if p.Trust == JoinGroup {
			rows[1].hint = "Join with an existing empty folder. Nothing is archived."
			rows = append(rows, field{"Identity", p.Identity, "Choose your own identity directory. Keep its key private."})
		}
		return rows
	}
}

func (w *wizard) validate() string {
	p := w.plan()
	// Put the cursor on the missing field so Space immediately edits it.
	for i, f := range w.fields() {
		switch {
		case f.name == "Password" && strings.TrimSpace(p.Phrase) == "":
			w.row = i
			return "Set a shared password with Space before continuing."
		case (f.name == "Invitation" || f.name == "Identity") && p.Identity == "":
			w.row = i
			return "Choose the private identity issued to this device."
		case (f.name == "Save to" || f.name == "Sync folder") && p.Folder == "":
			w.row = i
			return "Choose a folder with Space before continuing."
		case f.name == "Folder ID" && p.FolderID == "":
			w.row = i
			return "Enter the shared folder ID."
		}
	}
	return ""
}

func (w *wizard) change() tea.Cmd {
	p := w.plan()
	f := w.fields()[w.row]
	switch f.name {
	case participants:
		if !f.selected(p) {
			p.Trust = f.value
			p.Phrase, p.Identity = "", ""
			if p.Trust == YOLO {
				p.Receive = "automatic"
			}
		}
	case behavior:
		p.Receive = f.value
	case "Group":
		if p.Trust == CreateGroup {
			p.Trust = JoinGroup
		} else {
			p.Trust = CreateGroup
		}
		p.Identity = ""
	default:
		t := textinput.New()
		t.Width = max(8, w.width-10)
		t.Prompt = "› "
		t.Placeholder = "Absolute path or ~/…"
		if f.name == "Password" {
			t.Placeholder = "Shared password"
			t.EchoMode = textinput.EchoPassword
			t.EchoCharacter = '•'
			t.SetValue(p.Phrase)
		} else {
			if f.name == "Folder ID" {
				t.Placeholder = "Public folder ID"
			}
			t.SetValue(f.value)
		}
		// Avoid asynchronous clipboard reads after switching fields. Bracketed paste still works.
		t.KeyMap.Paste.SetEnabled(false)
		w.edit = &t
		return t.Focus()
	}
	return nil
}

func (w *wizard) saveField() {
	v := w.edit.Value()
	p := w.plan()
	switch w.fields()[w.row].name {
	case "Password":
		p.Phrase = v
	case "Invitation", "Identity":
		p.Identity = strings.TrimSpace(v)
	case "Folder ID":
		p.FolderID = strings.TrimSpace(v)
	default:
		p.Folder = strings.TrimSpace(v)
	}
	w.edit = nil
}

func (w *wizard) Init() tea.Cmd {
	if w.ticking || w.static || w.review || w.saving || w.done || w.canceled || w.profiles != nil {
		return nil
	}
	w.ticking = true
	return tea.Tick(460*time.Millisecond, func(time.Time) tea.Msg { return setupTick{w} })
}

func (w *wizard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		w.width, w.height = v.Width, v.Height
		if w.edit != nil {
			w.edit.Width = max(8, w.width-10)
		}
	case setupTick:
		if v.w == w {
			w.ticking = false
			if !w.static {
				w.frame = (w.frame + 1) % diagramFrames
				return w, w.Init()
			}
		}
	case setupSaved:
		if v.w != w || !w.saving {
			return w, nil
		}
		w.saving = false
		if v.err != nil {
			w.review = false
			w.problem = v.err.Error()
			return w, w.Init()
		}
		w.scroll = 0
		w.done = true
		w.result = v.selection
		w.plans[1].Phrase = ""
		if !w.embedded && !w.options.Existing && w.plan().Preset != FolderSync {
			return w, tea.Quit
		}
	case tea.KeyMsg:
		key := v.String()
		if w.saving {
			return w, nil
		}
		if w.profiles != nil {
			return w, w.profileKey(key)
		}
		if w.done {
			if (key == "enter" || key == "o") && (w.width < 72 || w.height < 20) {
				return w, nil
			}
			if w.result.Saved != nil {
				if key == "c" {
					w.showCommand = !w.showCommand
					w.scroll = 0
					return w, nil
				}
				if key == "enter" {
					w.switchTo = w.result.Saved
					return w, tea.Quit
				}
				if key == "o" && !w.embedded {
					return w, tea.Quit
				}
			}
			if key == "enter" || key == "esc" || key == "q" || key == "ctrl+c" {
				w.canceled = w.embedded || key != "enter"
				return w, tea.Quit
			}
			return w, w.scrollKey(key)
		}
		if key == "ctrl+c" {
			w.canceled = true
			return w, tea.Quit
		}
		if w.edit != nil {
			switch key {
			case "esc":
				w.edit = nil
			case "enter":
				w.saveField()
			default:
				var cmd tea.Cmd
				*w.edit, cmd = w.edit.Update(v)
				return w, cmd
			}
			return w, nil
		}
		if w.review {
			switch key {
			case "q":
				w.canceled = true
				return w, tea.Quit
			case "esc", "left", "backspace":
				w.review = false
				return w, w.Init()
			case "a":
				if w.width < 72 || w.height < 20 || w.options.Apply == nil {
					return w, nil
				}
				p, apply, ctx := *w.plan(), w.options.Apply, w.ctx
				w.saving = true
				return w, func() tea.Msg {
					result, err := apply(ctx, p)
					return setupSaved{w, result, err}
				}
			}
			return w, w.scrollKey(key)
		}
		if key == "esc" || key == "q" {
			w.canceled = true
			return w, tea.Quit
		}
		if w.width < 72 || w.height < 20 {
			return w, nil
		}
		w.problem = ""
		switch key {
		case "p":
			w.openProfiles()
		case "left", "right", "tab", "shift+tab", "1", "2", "3":
			switch key {
			case "left", "shift+tab":
				w.tab = (w.tab + 2) % 3
			case "right", "tab":
				w.tab = (w.tab + 1) % 3
			default:
				w.tab = int(key[0] - '1')
			}
			w.row, w.frame = 0, 0
			// Return to the selected answer. Enter after comparing presets
			// must not replace a private group with the first (open) option.
			for i, f := range w.fields() {
				if f.selected(w.plan()) {
					w.row = i
					break
				}
			}
		case "up", "down", "j", "k":
			delta := 1
			if key == "up" || key == "k" {
				delta = -1
			}
			n := len(w.fields())
			w.row = (w.row + delta + n) % n
		case " ", "e":
			return w, w.change()
		case "m":
			w.static = !w.static
			return w, w.Init()
		case "enter":
			// Never take an unselected answer to review with the old policy.
			if !w.fields()[w.row].selected(w.plan()) {
				return w, w.change()
			}
			if w.problem = w.validate(); w.problem == "" {
				w.review = true
				w.scroll = 0
			}
		}
	}
	return w, nil
}

func (w *wizard) scrollKey(key string) tea.Cmd {
	if key == "up" || key == "down" {
		w.scroll = min(max(0, w.scroll+step(key)), max(0, len(w.summary())-w.height+6))
	}
	return nil
}

// Configure runs before a profile is initialized or a peer is attached.
func Configure(ctx context.Context, opts SetupOptions) (SetupResult, bool, error) {
	w := newWizard(ctx, opts, false)
	_, err := tea.NewProgram(w, tea.WithAltScreen(), tea.WithoutSignalHandler(), tea.WithContext(ctx)).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return SetupResult{}, false, err
	}
	if p := w.switchTo; p != nil {
		return SetupResult{Selection: p.Selection, Saved: p}, p.Receive != "", nil
	}
	if !w.done || w.canceled {
		return SetupResult{}, false, context.Canceled
	}
	w.result.Saved = nil
	return w.result, w.plan().Receive != "", nil
}
