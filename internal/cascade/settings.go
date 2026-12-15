package cascade

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	settingReceiving = iota
	settingDestinations
	settingSources
	settingConnection
	settingSetup
	settingCount
)

func (m model) firstSetting() int {
	if m.interactive() {
		return settingSources
	}
	return settingReceiving
}

func (m model) downloadsOnly() bool {
	return m.snap.LAN != "" || m.host.LAN != "" || m.host.LocalOnly && !m.host.Insecure
}

func (m model) canInspect(peer dm.Peer) bool {
	// A jump from Peers must actually land on the transfer tree. If an
	// editor or a confirmation is open, keep that work in place instead.
	return m.job().Device(peer.ID).ID != "" && !m.downloadOverlay()
}

func (m *model) openSetting() tea.Cmd {
	if m.settingsRow < m.firstSetting() {
		return nil
	}
	switch m.settingsRow {
	case settingReceiving:
		return m.openReceiving(true)
	case settingDestinations:
		return m.openReceiving(false)
	case settingSources:
		if m.catalogError != nil || len(m.settings.Providers) == 0 {
			return nil
		}
		m.page = pageSources
		m.notice = ""
		if m.disabled == nil {
			m.openSources()
		}
	case settingConnection:
		m.page = pageConnection
		return m.readHost
	case settingSetup:
		return m.openWizard(false)
	}
	return nil
}

func (m *model) openWizard(saved bool) tea.Cmd {
	if m.setupOptions.Apply == nil {
		return nil
	}
	w := newWizard(m.ctx, m.setupOptions, true)
	w.width, w.height = m.width, m.height
	if saved {
		w.openProfiles()
		w.direct = w.profiles != nil
	}
	m.wizard = w
	return w.Init()
}

func (m model) connectionLabel() string {
	switch {
	case m.host.LocalOnly:
		return "Local downloads only"
	case m.host.LAN == "open" || m.snap.LAN == "open":
		return "Open LAN"
	case m.host.LAN == "named" || m.snap.LAN == "named":
		return "Named LAN"
	case m.host.LAN == "yolo" || m.snap.LAN == "yolo":
		return YOLO + " · shared controls"
	case m.hostError != nil:
		return "Unavailable"
	case m.host.PID == 0:
		return "Checking…"
	case m.host.Permanent != nil && m.host.Permanent.Configured:
		return "Sync workspace"
	default:
		return "Invitation group"
	}
}

func homeFolder(path string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	return path
}

func (m model) settingsView(body []string) string {
	w := m.width
	body[0] = hot("  Settings   /   This device")
	policy := "Checking…"
	if i := slices.Index(policies, m.snap.Device.Mode); i >= 0 {
		policy = policyNames[i]
	}
	if m.host.LocalOnly {
		policy = "Off on this device"
	}
	sources := fmt.Sprintf("%d of %d enabled", m.settings.EnabledCount(), len(m.settings.Providers))
	if m.catalogError != nil {
		sources = "Unavailable"
	}
	inbox := homeFolder(m.snap.Folder)
	rows := [settingCount]struct{ title, value, hint string }{
		settingReceiving:    {"Receiving", policy, "Receive new downloads automatically, ask first or turn them off."},
		settingDestinations: {"Destinations", inbox, "Change your inbox or choose which folders a sender can request."},
		settingSources:      {"Search sources", sources, "Choose which sites GoSync searches."},
		settingConnection:   {"Connection details", m.connectionLabel(), "Check who can connect and view device information."},
		settingSetup:        {"Setup wizard", "New or saved profile", "Create a setup or switch to a saved Solo or Cascade profile."},
	}
	start := m.firstSetting()
	if m.host.LocalOnly {
		body[9] = dim("  This computer keeps its own downloads. GoSync sharing is off.")
	} else if m.interactive() {
		body[9] = dim("  This terminal sends your downloads to services.")
		body[10] = dim("  Files started on other devices stay there.")
	}
	for i, row := range rows {
		if i < start || i == settingSetup && m.setupOptions.Apply == nil {
			continue
		}
		prefix := "    "
		if i == m.settingsRow {
			prefix = "  › "
		}
		line := pad(prefix+row.title, 28) + pad(clean(row.value, w-33), w-33) + "  →  "
		body[2+2*(i-start)] = selectLine(line, i == m.settingsRow, w)
	}
	body[11] = rule(w)
	body[12] = dim("  " + rows[m.settingsRow].hint)
	if m.settingsRow == settingSources && m.catalogError != nil {
		body[12] = hot("  " + clean(m.catalogError.Error(), w-4))
	} else if m.settingsRow == settingReceiving && m.host.LocalOnly {
		body[12] = dim("  This profile keeps downloads on this computer.")
	}
	switch {
	case m.interactive() && m.snap.LAN == "open":
		body[14] = hot("  Open LAN · nearby services can receive your downloads.")
	case m.host.Insecure:
		body[14] = hot("  Folder sync on this workspace is unauthenticated.")
	case m.host.LAN == "open" || m.snap.LAN == "open":
		body[14] = hot("  Open LAN · nearby GoSync peers can send and receive downloads.")
	case m.hostError != nil:
		body[14] = hot("  Connection details unavailable. Press r to retry.")
	}
	if m.setupOptions.Profiles != nil {
		return hints("↑↓", "Choose", "Enter", "Open", "p", "Saved profiles", "Esc", "Back", "F2", "Menu")
	}
	return hints("↑↓", "Choose", "Enter", "Open", "Esc", "Back", "F2", "Menu")
}

func (m model) connectionView(body []string) string {
	w, p := m.width, m.host
	body[0] = hot("  Settings   /   Connection details")
	footer := hints("r", "Refresh", "Esc", "Settings", "F2", "Menu")
	if m.setupOptions.Profiles != nil {
		footer = hints("p", "Saved profiles", "r", "Refresh", "Esc", "Settings", "F2", "Menu")
	}
	if m.hostError != nil {
		body[2] = hot("  " + clean(m.hostError.Error(), w-4))
		return footer
	}
	if p.PID == 0 {
		body[2] = dim("  Checking this device…")
		return footer
	}
	security, discovery := "Mutual TLS", "Manual addresses"
	if p.Discovery {
		discovery = "Automatic · mDNS"
	}
	if p.LocalOnly {
		security, discovery = "Local downloads only", "Off"
	}
	for i, row := range [][2]string{
		{"Network", m.connectionLabel()}, {"Discovery", discovery}, {"Security", security},
		{"Device", p.Downloads.Device.Name}, {"Device ID", p.Downloads.Device.ID},
		{"Host", fmt.Sprintf("%s · PID %d", p.Owner, p.PID)},
	} {
		body[2+i] = dim(pad("  "+row[0], 18)) + clean(row[1], w-20)
	}
	if (p.LAN == "named" || p.LAN == "yolo") && p.LANInterface != "" {
		body[8] = dim(pad("  Interface", 18)) + clean(p.LANInterface+" · "+p.LANAddress, w-20)
	} else if !p.LocalOnly && p.LAN == "" && p.Group != "" {
		body[8] = dim(pad("  Trust group", 18)) + clean(p.Group, w-20)
	}
	if m.snap.Role != "" {
		body[9] = dim(pad("  Role", 18)) + m.roleLabel()
	}
	body[10] = rule(w)
	switch {
	case p.Insecure:
		body[12] = hot("  This workspace allows unauthenticated folder sync.")
		body[13] = dim("  Downloads stay on this computer.")
	case p.LocalOnly:
		body[12] = dim("  This computer can download files. Sharing is off.")
		if m.setupOptions.Profiles != nil {
			body[13] = strong(sky, "  Press p to switch to a saved Cascade profile.")
			body[14] = dim("  To create one, open Settings → Setup wizard.")
		}
	case p.LAN == "open" && m.interactive():
		body[12] = hot("  Nearby services can receive files you start here.")
		body[13] = dim("  Set a shared phrase at startup to limit who can join.")
	case p.LAN == "open":
		body[12] = hot("  Anyone running GoSync on this LAN can send and receive downloads.")
		body[13] = dim("  Set a shared phrase at startup to limit who can join.")
	case p.LAN == "named":
		body[12] = dim("  Only peers with the same shared phrase can join.")
	case p.LAN == "yolo" && m.interactive():
		body[12] = dim("  Send only · YOLO peers cannot browse your folders or send here.")
		body[13] = dim("  Ctrl+P → s opens a receiver’s settings.")
	case p.LAN == "yolo":
		body[12] = hot("  Everyone with the YOLO password can browse folder names,")
		body[13] = hot("  change your inbox and change how you receive files.")
		body[14] = dim("  Ctrl+P → s opens the selected computer’s settings.")
	default:
		body[12] = dim("  Peers must belong to the same trust group.")
	}
	return footer
}
