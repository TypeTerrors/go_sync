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
	NamedLAN    = "Named LAN"
	CreateGroup = "Create a group"
	JoinGroup   = "Join a group"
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
}

type SetupOptions struct {
	Existing bool
	Apply    func(context.Context, SetupPlan) (SetupResult, error)
}

type field struct {
	name, value, hint string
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
			{Preset: Cascade, Folder: "~/Downloads/GoSync", Trust: NamedLAN},
			{Preset: FolderSync, Trust: CreateGroup, FolderID: "workspace"},
		},
	}
}

func (w *wizard) plan() *SetupPlan { return &w.plans[w.tab] }

func (w *wizard) fields() []field {
	p := w.plan()
	switch p.Preset {
	case Solo:
		return []field{{"Save to", p.Folder, "Use a dedicated local folder. No GoSync peers."}}
	case Cascade:
		start := map[string]string{"": "Send only", "automatic": "Receive automatically", "manual": "Ask before receiving"}[p.Receive]
		hint := "Send new downloads while this terminal is open. Skip incoming copies."
		if p.Receive != "" {
			hint = "A receiving service stays on after the terminal closes."
		}
		rows := []field{{"This device", start, hint},
			{"Trust", p.Trust, "Use a strong shared phrase or a private invitation."}}
		switch p.Trust {
		case NamedLAN:
			secret := "Set a phrase"
			if p.Phrase != "" {
				secret = "••••••••  ·  set"
			}
			rows = append(rows, field{"Phrase", secret, "Use the same private phrase on each device."})
		case JoinGroup:
			rows = append(rows, field{"Invitation", p.Identity, "Use the identity directory issued to this device."})
		}
		return append(rows, field{"Save to", p.Folder, "Your local downloads and default inbox."})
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
	if strings.TrimSpace(p.Folder) == "" {
		return "Choose a folder with Space before continuing."
	}
	if p.Trust == NamedLAN && strings.TrimSpace(p.Phrase) == "" {
		return "Set a private phrase or choose an invitation group."
	}
	if p.Trust == JoinGroup && strings.TrimSpace(p.Identity) == "" {
		return "Choose the private identity issued to this device."
	}
	if p.Preset == FolderSync && strings.TrimSpace(p.FolderID) == "" {
		return "Enter the shared folder ID."
	}
	return ""
}

func (w *wizard) change() tea.Cmd {
	p := w.plan()
	f := w.fields()[w.row]
	switch f.name {
	case "This device":
		p.Receive = map[string]string{"": "automatic", "automatic": "manual", "manual": ""}[p.Receive]
	case "Trust", "Group":
		switch p.Trust {
		case NamedLAN:
			p.Trust = CreateGroup
		case CreateGroup:
			p.Trust = JoinGroup
		case JoinGroup:
			p.Trust = NamedLAN
			if p.Preset == FolderSync {
				p.Trust = CreateGroup
			}
		}
		p.Phrase, p.Identity = "", ""
	default:
		t := textinput.New()
		t.Width = max(8, w.width-10)
		t.Prompt = "› "
		t.Placeholder = "Absolute path or ~/…"
		if f.name == "Phrase" {
			t.Placeholder = "Private phrase"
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
	case "Phrase":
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
	if w.ticking || w.static || w.review || w.saving || w.done || w.canceled {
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
				w.frame = (w.frame + 1) % 24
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
		if w.done {
			if key == "enter" && (w.width < 72 || w.height < 20) {
				return w, nil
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
func Configure(ctx context.Context, opts SetupOptions) (peerprofile.Selection, bool, error) {
	w := newWizard(ctx, opts, false)
	_, err := tea.NewProgram(w, tea.WithAltScreen(), tea.WithoutSignalHandler(), tea.WithContext(ctx)).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return peerprofile.Selection{}, false, err
	}
	if !w.done || w.canceled {
		return peerprofile.Selection{}, false, context.Canceled
	}
	return w.result.Selection, w.plan().Receive != "", nil
}
