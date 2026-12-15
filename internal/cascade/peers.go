package cascade

import (
	"fmt"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
)

// A remembered folder belongs to the origin. Resetting it needs no connection
// to the receiver. Selecting a new one always uses its live, approved menu.
func (m model) canSetPeerFolder(p dm.Peer) bool {
	_, saved := m.snap.Preferences[p.ID]
	return !m.downloadOverlay() && (saved || whyDefault(p) == "")
}

func (m *model) peersKey(key string) tea.Cmd {
	peers := m.routePeers()
	if len(peers) == 0 {
		return nil
	}
	i := m.peerIndex(peers)
	p := peers[i]
	switch key {
	case "up", "down":
		m.inspectID = peers[(i+step(key)+len(peers))%len(peers)].ID
	case "s":
		if !m.downloadOverlay() {
			m.inspectID = p.ID
			return m.openPeerSettings(p)
		}
	case "u":
		if !m.downloadOverlay() {
			m.page, m.showFolders = pageMain, false
			m.editNextTargets()
		}
	case "enter":
		if m.canInspect(p) {
			m.page, m.showFolders = pageMain, false
			m.input.Blur()
			m.detail = false
			m.deviceID, m.layout, m.transfer = p.ID, transferView, true
			return nil
		}
		fallthrough
	case "right":
		if m.canSetPeerFolder(p) {
			m.inspectID = p.ID
			cmd := m.openOptions(p, "")
			m.options.preference = true
			return cmd
		}
	}
	return nil
}

func (m model) noPeers(body []string) {
	body[3] = strong(text, "  No peers yet. You can download on this computer right away.")
	switch {
	case m.host.LocalOnly:
		body[5] = dim("  This profile keeps downloads on this computer.")
	case m.snap.LAN == "open" || m.host.LAN == "open":
		body[5] = dim("  For a second copy, run this on another computer on your trusted LAN")
		body[7] = strong(mint, "    gosync --service")
		body[9] = dim("  GoSync finds it automatically. Leave this window open.")
	case m.snap.LAN == "yolo" || m.host.LAN == "yolo":
		body[5] = dim("  Run this on another computer and enter the same YOLO password")
		body[7] = strong(mint, "    gosync --yolo")
		body[9] = dim("  Group members can change a receiver’s inbox and receiving mode.")
	case m.snap.LAN == "named" || m.host.LAN == "named":
		body[5] = dim("  On another computer, run this and enter the same network phrase")
		body[7] = strong(mint, "    gosync --service --network -")
		body[9] = dim("  GoSync finds matching services automatically.")
	default:
		body[5] = dim("  Start GoSync on another computer in your group.")
	}
}

func (m model) peersView(body []string) string {
	if m.options != nil && m.options.preference {
		m.optionsView(body)
		return hints("↑↓", "Folder", "Enter", "Save", "Esc", "Back")
	}
	w, n := m.width, len(body)
	body[0] = hot("  Peers")
	peers := m.routePeers()
	if len(peers) == 0 {
		m.noPeers(body)
		return hints("F2", "Menu", "Esc", "Back")
	}
	body[1] = dim("  GoSync shares new downloads with all eligible devices by default.")
	if len(m.targets) > 0 {
		body[1] = hot("  Next download   ·   " + quantity(len(m.targets), "device") + " selected")
	}
	selected := m.peerIndex(peers)
	limit := n - 9
	start := max(0, selected-limit+1)
	nameWidth := min(30, w-52)
	body[3] = dim(pad("    Device", nameWidth) + pad("Link", 11) + pad("Role / Receiving", 22) + "Future downloads")
	for i := start; i < min(len(peers), start+limit); i++ {
		p := peers[i]
		link := "Direct"
		if p.Mode == "" {
			link = "Relayed"
		}
		if !p.Online {
			link = "Offline"
		}
		folder := "—"
		if saved, ok := m.snap.Preferences[p.ID]; ok {
			folder = saved.Label
		} else if p.Online && p.Role != peerprofile.Interactive && p.Mode != "" && p.Mode != "off" {
			folder = "Default inbox"
		}
		prefix := "    "
		if i == selected {
			prefix = "  › "
		}
		row := pad(prefix+clean(p.Name, nameWidth-5), nameWidth) + pad(link, 11) +
			pad(peerRole(p), 22) + clean(folder, w-nameWidth-34)
		body[4+i-start] = selectLine(row, selected == i, w)
	}
	body[n-5] = rule(w)
	p := peers[selected]
	body[n-4] = dim("  Device   ") + clean(p.ID, w-14)
	keys := []string{"↑↓", "Peer"}
	inspect := m.canInspect(p)
	if inspect {
		body[n-3] = dim("  Copy     ") + clean(m.job().Name, w-14)
		keys = append(keys, "Enter", "Inspect copy")
	}
	if m.canSetPeerFolder(p) {
		key := "Enter"
		if inspect {
			key = "→"
		}
		keys = append(keys, key, "Folder")
	}
	switch {
	case m.savedPeer == p.ID:
		folder := "Default inbox"
		if saved, ok := m.snap.Preferences[p.ID]; ok {
			folder = saved.Label
		}
		body[n-2] = strong(mint, fmt.Sprintf("  Saved   ·   %s  →  %s", clean(p.Name, 20), clean(folder, w-41)))
	case m.downloadOverlay():
		body[n-2] = dim("  Return to Downloads to finish the open action first.")
	case (m.snap.LAN == "yolo" || m.host.LAN == "yolo") && p.Online && p.Mode != "" && p.Role != peerprofile.Interactive:
		body[n-2] = dim("  YOLO   ·   Press s to change this peer’s inbox or receiving mode.")
	case whyDefault(p) != "":
		body[n-2] = dim("  " + whyDefault(p))
	default:
		body[n-2] = dim("  Choose an approved folder on this peer for future downloads.")
	}
	if !m.downloadOverlay() {
		keys = append(keys, "s", "Settings", "u", "Receivers")
		if w < 86 && inspect {
			return hints(append(keys, "Esc", "Back")...)
		}
	}
	return hints(append(keys, "F2", "Menu", "Esc", "Back")...)
}
