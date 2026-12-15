package cascade

import (
	"fmt"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
)

// The first screen is still the search field. Show the live network instead of
// an empty result table until the user starts typing or a job arrives.
func (m model) atStart() bool {
	return !m.submitted && !m.busy && len(m.snap.Jobs) == 0 && len(m.filtered) == 0 &&
		strings.TrimSpace(m.input.Value()) == "" && m.settings.EnabledCount() > 0
}

// Only direct receivers can advertise preferences. A progress report from a
// relay or a second send-only terminal is not evidence of a receiver.
func (m model) receiverSummary() (string, string) {
	if m.connectionError != "" || m.snap.Device.ID == "" {
		return "Checking this device…", ""
	}
	if m.host.LocalOnly {
		return "Local downloads only", "This profile keeps downloads on this computer."
	}
	if m.snap.Role == peerprofile.Service {
		switch m.snap.Device.Mode {
		case "automatic":
			if m.snap.LAN != "yolo" {
				return "Ready to receive", "Start a download on another computer to see its progress here."
			}
		case "manual":
			return "Ask before receiving", "You can approve incoming downloads here."
		case "off":
			return "Receiving is off", "Open Settings to change which downloads this service accepts."
		}
	}
	if len(m.targets) > 0 {
		return quantity(len(m.targets), "receiver") + " selected", "Only your selection will receive the next download."
	}

	var names []string
	manual := 0
	for _, p := range m.snap.Peers {
		if !p.Online || p.Role == peerprofile.Interactive {
			continue
		}
		switch p.Mode {
		case "automatic":
			names = append(names, clean(p.Name, 18))
		case "manual":
			manual++
		}
	}
	if len(names) > 0 {
		label := strings.Join(names[:min(2, len(names))], "  ·  ")
		if len(names) > 2 {
			label += fmt.Sprintf("  +%d", len(names)-2)
		}
		return "Automatic copies  →  " + label, "Receivers get verified chunks while you download."
	}
	if manual > 0 {
		return "Approval required on " + quantity(manual, "device"), "These devices ask before accepting a download."
	}
	switch m.snap.LAN {
	case "open":
		return "No receivers yet", "Run gosync --service on another computer to add it automatically."
	case "named":
		return "No receivers yet", "Start a service with the same private phrase on another computer."
	case "yolo":
		if m.interactive() {
			return "No receivers yet", "Choose Cascade → YOLO on a second computer and enable receiving."
		}
		return "Ready to send and receive", "Run gosync --yolo on another computer with the same password."
	}
	return "No receivers online", "You can download without another computer."
}

func (m model) startView(l []string, w int) {
	// Even a 72 × 20 terminal has 11 body lines after the search field.
	padTop := min(2, (len(l)-11)/3)
	l = l[padTop:]
	l[0] = hot("  Download here")
	if m.input.Focused() {
		l[1] = "  Type to search. Press Enter, then " + hot("d") + " on a result to download."
	} else {
		l[1] = "  Press / to type a search or paste a link."
	}
	l[2] = dim("  Or paste a magnet, info hash or URL and press Enter.")
	if m.snap.Folder != "" {
		l[3] = dim("  Save to   ") + strong(sky, clean(homeFolder(m.snap.Folder), w-13))
	}
	i := 5
	if len(l) >= 14 {
		i++
	}
	l[i] = rule(w)
	heading, detail := m.receiverSummary()
	l[i+1] = ends(strong(mint, "  "+heading), hints("Ctrl+P", "Peers")+"  ", w)
	l[i+2] = dim("  " + detail)
	if m.interactive() && m.snap.LAN != "" {
		l[i+4] = dim("  Send only means this computer skips other devices’ downloads.")
	}
	switch {
	case m.snap.LAN == "yolo" && m.interactive():
		l[i+3] = dim("  YOLO · Ctrl+P → s to manage a receiver. Close the last terminal to stop.")
	case m.snap.LAN == "yolo":
		l[i+3] = dim("  YOLO stays on after you close this terminal. Ctrl+P → s for controls.")
	case m.snap.Role == peerprofile.Service:
		l[i+3] = dim("  Closing this terminal leaves the service running.")
	case m.snap.LAN == "open":
		l[i+3] = dim("  Open LAN shares with nearby services. Use a trusted network.")
	case m.snap.LAN == "named":
		l[i+3] = dim("  Named LAN limits sharing to devices with the same phrase.")
	}
}

// The tour never submits a draft, starts a service or changes a profile.
func (m *model) startKey(key string) tea.Cmd {
	switch key {
	case "f1":
		m.page = pageTour
		m.tourStep = 0
	case "ctrl+p":
		m.page = pagePeers
	}
	return m.readHost
}

var tourTitles = [...]string{"Download a torrent", "Send copies as you download", "Work on a project", "Back up and recover"}

func (m *model) tourKey(key string) {
	switch key {
	case "1", "2", "3", "4":
		m.tourStep = int(key[0] - '1')
	case "left", "up":
		m.tourStep = max(0, m.tourStep-1)
	case "right", "down":
		m.tourStep = min(len(tourTitles)-1, m.tourStep+1)
	case "enter":
		if m.tourStep < len(tourTitles)-1 {
			m.tourStep++
		} else {
			m.page = pageMain
		}
	case "p", "ctrl+p":
		m.page = pagePeers
	case "f1":
		m.page = pageMain
	}
}

func (m model) tourView(body []string) string {
	step := m.tourStep
	i := min(3, (len(body)-16)/2)
	body[i] = ends(hot("  Quick tour   /   ")+strong(text, tourTitles[step]), dim(fmt.Sprintf("%d of %d  ", step+1, len(tourTitles))), m.width)
	body = body[i+2:]
	origin := strong(accent, "Origin")
	arrow := dim("  ───→  ")
	switch step {
	case 0:
		body[0] = "  The computer that starts a download is the " + origin + "."
		body[2] = "    " + strong(sky, "Link or search result") + arrow + origin + dim("  ·  This computer")
		body[4] = "  Paste a magnet, info hash or URL and press Enter."
		body[5] = "  Or type a title, press Enter, then press d on a result."
		body[7] = strong(mint, "  One computer is enough")
		body[8] = "  If no receiver joins, the file stays here."
		body[9] = "  Open LAN can share with nearby GoSync services automatically."
		body[10] = "  Only use Open LAN on a network you trust."
		body[12] = dim("  Jump to    2  Send a copy     3  Sync a project     4  Backups")
	case 1:
		body[0] = "  Run " + hot("gosync --service") + " on the other computer."
		body[1] = "  Start either one first. Open LAN finds it automatically."
		body[3] = dim("  Example   ·   One download, three computers")
		body[5] = "    " + pad(origin, 14) + arrow + pad(strong(mint, "NAS"), 14) + arrow + strong(sky, "Desktop")
		body[6] = "    " + pad(bar(80, 12), 22) + pad(bar(60, 12), 22) + bar(35, 12)
		body[7] = dim("    " + pad("Downloads", 22) + pad("Stores and relays", 22) + "Stores a copy")
		body[9] = "  Receivers forward verified chunks while saving to their inbox."
		body[10] = "  For another folder, press p, select a peer, then → and Enter."
		body[11] = "  Check the intended copy before deleting the original."
		body[12] = dim("  On a send-only laptop, wait for Safe to disconnect to exit.")
		if m.host.LocalOnly {
			body[0] = "  Your local-only profile does not share downloads."
			body[1] = "  This example shows how two services work on a shared network."
		} else if m.snap.LAN == "yolo" {
			body[0] = "  Run " + hot("gosync --yolo") + " on each new computer."
			body[1] = "  Enter the same YOLO password to share receiving controls."
			body[10] = "  Press Ctrl+P, select a peer, then s to change its inbox."
		} else if m.snap.LAN == "named" {
			body[0] = "  Run " + hot("gosync --service --network -") + " on a new receiver."
			body[1] = "  Enter the same private phrase. Start either one first."
		} else if m.snap.LAN == "" {
			body[0] = "  Start a receiving service in the same trusted group."
			body[1] = "  Both computers need compatible profiles."
		}
	case 2:
		body[0] = "  Set up permanent folder sync for a project you edit on both."
		body[2] = "    " + strong(sky, "Laptop") + dim("   ←───   project files   ───→   ") + strong(mint, "Desktop")
		body[4] = "  Use separate identities from one project authority."
		body[5] = "  Seed the reviewed folder on one peer. Join with an empty folder."
		body[6] = "  Wait for the latest edits to arrive before switching computers."
		body[8] = hot("  Changes and deletions travel both ways.")
		body[9] = "  Keep secrets and generated files out with .gosyncignore."
		body[11] = dim("  Setup    gosync trust --help    ·    gosync init --help")
		body[12] = dim("  Guide    docs/PROJECTS.md")
	case 3:
		body[0] = "  A synchronized copy also receives deletions. Keep a backup apart."
		body[2] = "    " + strong(sky, "Stopped replica") + arrow + strong(mint, "Archive") + arrow + strong(sky, "New folder")
		body[4] = "  Back up a verified replica outside the shared folder."
		body[5] = "  Protect the archive and keep its SHA-256 separately."
		body[6] = "  Recover into a fresh folder. Test the files before reconnecting."
		body[8] = hot("  Need one earlier file?")
		body[9] = "  Check gosync history on a peer that received the change."
		body[11] = dim("  Tools    gosync backup --help   ·    gosync recover --help")
		body[12] = dim("  Guide    docs/RECOVERY.md")
	}
	footer := "Next"
	if step == len(tourTitles)-1 {
		footer = "Done"
	}
	return hints("1–4", "Jump", "←→", "Step", "Enter", footer, "p", "Peers", "Esc", "Back")
}
