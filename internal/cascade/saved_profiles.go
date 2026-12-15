package cascade

import (
	"fmt"

	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
)

// SavedProfile contains display data for a local downloads identity. Never
// send a network key, group credential or the raw host options to the UI.
type SavedProfile struct {
	peerprofile.Selection
	Preset, Trust, Folder, Receive, ID string
	Default, Stopped                   bool
	Current                            RunningPeer
	StopCurrent                        bool
}

// RunningPeer is a read-only snapshot from the local control socket. It is
// never saved in selected-peer.json or accepted from a remote computer.
type RunningPeer struct {
	Profile, ID, Problem string
	PID, Terminals       int
	Temporary            bool
}

// Switching away from a service requires a distinct, explicit key. An
// embedded last terminal can already close its own temporary peer safely.
func (p SavedProfile) handoff(embedded bool) (stop bool, warning string) {
	c := p.Current
	if c.Profile == p.Profile && c.Profile != "" {
		return false, ""
	}
	if c.Problem != "" {
		return false, c.Problem
	}
	if c.Profile == "" {
		return false, ""
	}
	if c.Terminals > 1 || !embedded && (c.Terminals > 0 || c.Temporary) {
		return false, "Close the other GoSync terminal first, then reopen setup."
	}
	if c.Temporary {
		return false, ""
	}
	return true, fmt.Sprintf("Stop service %.8s before switching? Its files stay here.", c.ID)
}

func (p SavedProfile) role() string {
	if p.Preset == Solo {
		return "Local downloads only"
	}
	if p.Receive == "off" {
		return "Receiving off · service"
	}
	return (field{name: behavior, value: p.Receive}).answer(false)
}

func (w *wizard) openProfiles() {
	if w.options.Profiles == nil {
		return
	}
	list, err := w.options.Profiles()
	if err != nil {
		w.problem = err.Error()
		return
	}
	if len(list) == 0 {
		w.problem = "No saved Solo or Cascade profiles available."
		return
	}
	w.profiles, w.choice = list, 0
}

func (w *wizard) profileKey(key string) tea.Cmd {
	switch key {
	case "q", "ctrl+c":
		w.canceled = true
		return tea.Quit
	case "esc", "backspace", "left":
		if w.review {
			w.review = false
			return nil
		}
		if w.direct {
			w.canceled = true
			return tea.Quit
		}
		w.profiles = nil
		return w.Init()
	}
	if w.width < 72 || w.height < 20 {
		return nil
	}
	if w.review {
		stop, note := w.profiles[w.choice].handoff(w.embedded)
		if key == "a" && note == "" || key == "s" && stop {
			w.switchTo = &w.profiles[w.choice]
			w.switchTo.StopCurrent = stop
			return tea.Quit
		}
		return nil
	}
	switch key {
	case "down", "j":
		w.choice = (w.choice + 1) % len(w.profiles)
	case "up", "k":
		w.choice = (w.choice + len(w.profiles) - 1) % len(w.profiles)
	case "enter":
		w.review = true
	}
	return nil
}

func (w *wizard) profilesView(l []string) string {
	p := w.profiles[w.choice]
	n := len(l)
	l[0] = ends(hot("  ▞▞ GOSYNC")+strong(text, "   /   Saved profiles"), dim("Solo & Cascade  "), w.width)
	if w.review {
		l[3] = strong(mint, "  Open "+p.Preset+" now and make it your default?")
		l[5] = "  " + p.Trust + "   ·   " + p.role()
		l[6] = "  " + clean(homeFolder(p.Folder), w.width-4)
		l[7] = dim("  Device ID   " + p.ID)
		l[9] = "  Future launches of GoSync will use this profile."
		l[10] = "  A running service keeps its current receiving policy."
		if p.Trust == OpenLAN {
			l[12] = hot("  Open LAN   ·   Trust everyone on every connected network.")
			l[13] = "  Any reachable GoSync service can get your downloads."
			l[14] = "  " + openLANNotice(p.Receive)
		} else if p.Trust == YOLO && p.Receive == "" {
			l[12] = "  You can manage YOLO receivers. They cannot browse this computer."
			l[13] = "  Sharing ends when you close the last terminal."
		} else if p.Trust == YOLO {
			l[12] = hot("  YOLO   ·   Everyone with the password can browse folder names,")
			l[13] = hot("  change the inbox and change receiving mode on this computer.")
		} else if p.Trust == NamedLAN {
			l[12] = "  Only computers with the shared password can join."
		}
		if p.Receive == "off" {
			l[16] = hot("  The service stays running with download receiving off.")
		} else if p.Receive != "" {
			l[16] = hot("  Receiving continues after this terminal closes.")
		}
		action := "Use now & make default"
		if p.Stopped {
			l[3] = strong(mint, "  Restart "+p.Preset+" now and make it your default?")
			l[10] = hot("  You stopped this peer. Confirm to restart it with these settings.")
			action = "Restart & make default"
		}
		l[n-1] = hints("  a", action, "Esc", "Back", "q", "Cancel")
		if stop, note := p.handoff(w.embedded); note != "" {
			l[10] = hot("  " + note)
			l[n-1] = hints("  Esc", "Back", "q", "Cancel")
			if stop {
				l[n-1] = hints("  s", "Stop & switch", "Esc", "Back", "q", "Cancel")
			}
		}
		return canvas(l, w.width)
	}
	l[3] = strong(text, "  Choose a saved profile to open and use by default.")
	visible := (n - 9) / 2
	start := max(0, w.choice-visible+1)
	for i, entry := range w.profiles[start:min(len(w.profiles), start+visible)] {
		focus := i+start == w.choice
		mark := "    "
		if focus {
			mark = "  › "
		}
		title := entry.Preset + "   ·   " + entry.Trust
		if entry.Default {
			title += "   ·   Default"
		}
		if entry.Profile == entry.Current.Profile && entry.Profile != "" {
			title += "   ·   Running"
		}
		if entry.Stopped {
			title += "   ·   Stopped"
		}
		row := 5 + 2*i
		l[row] = selectLine(ends(mark+title, "ID "+entry.ID[:min(8, len(entry.ID))]+"  ", w.width), focus, w.width)
		l[row+1] = dim("    " + clean(entry.role()+"   ·   "+homeFolder(entry.Folder), w.width-6))
	}
	l[n-3] = dim(fmt.Sprintf("  %d of %d   ·   Review before switching", w.choice+1, len(w.profiles)))
	l[n-1] = hints("  ↑↓", "Choose", "Enter", "Review", "Esc", "Back", "q", "Cancel")
	return canvas(l, w.width)
}
