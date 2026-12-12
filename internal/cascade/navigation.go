package cascade

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/tui"
	"github.com/TypeTerrors/go_sync/internal/version"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	pageMain = iota
	pageMenu
	pagePeers
	pageSettings
	pageReceiving
)

type navigation struct {
	receiving               receivingPage
	folders                 tea.Model
	showFolders             bool
	page, menuRow           int
	inspectID               string
	host                    control.Activity
	hostError, catalogError error
	arrival                 string
	arrivalUntil            time.Time
}

func RunFolders(ctx context.Context, c *control.Client, settings catalog.Settings, loadErr error, options tui.Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newModel(ctx, c, settings, catalog.Search)
	m.folders = tui.New(ctx, c, options)
	m.showFolders = true
	m.catalogError = loadErr
	return runProgram(ctx, m)
}

// Route asynchronous folder commands back to their own model even when the
// user has switched pages. In particular, a file picker finishing a directory
// read must never replace an active search or move the download selection.
type folderMessage struct{ message tea.Msg }

func folderCommand(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		switch v := msg.(type) {
		case nil, tea.QuitMsg:
			return msg
		case tea.BatchMsg:
			batch := make(tea.BatchMsg, 0, len(v))
			for _, c := range v {
				if c != nil {
					batch = append(batch, folderCommand(c))
				}
			}
			return batch
		}
		return folderMessage{msg}
	}
}

func (m *model) updateFolder(msg tea.Msg) tea.Cmd {
	if m.folders == nil {
		return nil
	}
	var cmd tea.Cmd
	m.folders, cmd = m.folders.Update(msg)
	return folderCommand(cmd)
}

func newArrival(before, after dm.Snapshot) (dm.Job, bool) {
	if before.Device.ID != "" && len(after.Jobs) > 0 {
		j := after.Jobs[0]
		if j.Origin != after.Device.ID && !slices.ContainsFunc(before.Jobs, func(old dm.Job) bool { return old.ID == j.ID }) {
			return j, true
		}
	}
	return dm.Job{}, false
}

type hostMessage struct {
	host control.Activity
	err  error
}

func (m model) readHost() tea.Msg {
	c, ok := m.client.(interface {
		Activity(context.Context) (control.Activity, error)
	})
	if !ok {
		return hostMessage{err: control.ErrUnavailable}
	}
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	p, err := c.Activity(ctx)
	return hostMessage{p, err}
}

func (m model) peerIndex(peers []dm.Peer) int {
	return max(0, slices.IndexFunc(peers, func(p dm.Peer) bool { return p.ID == m.inspectID }))
}

func (m *model) navigate(k tea.KeyMsg) tea.Cmd {
	key := k.String()
	if key == "f2" {
		if m.page == pageMenu {
			m.page = pageMain
			return nil
		}
		m.menuRow = 0
		if m.showFolders {
			m.menuRow = 1
		}
		m.page = pageMenu
		return m.readHost
	}
	if m.page == pageMain && m.showFolders {
		return m.updateFolder(k)
	}
	switch key {
	case "esc":
		m.page = pageMain
		return nil
	case "q":
		return tea.Quit
	}
	switch m.page {
	case pageMenu:
		switch key {
		case "up", "down":
			m.menuRow = (m.menuRow + step(key) + 4) % 4
		case "1", "2", "3", "4":
			m.menuRow = int(key[0] - '1')
			fallthrough
		case "enter":
			switch m.menuRow {
			case 0:
				if m.catalogError != nil {
					return nil
				}
				m.page, m.showFolders = pageMain, false
			case 1:
				if m.folders == nil {
					c, ok := m.client.(tui.Client)
					if !ok {
						m.hostError = control.ErrUnavailable
						return nil
					}
					m.folders = tui.New(m.ctx, c, tui.Options{})
					m.page, m.showFolders = pageMain, true
					sizeCmd := m.updateFolder(tea.WindowSizeMsg{Width: m.width, Height: m.height})
					return tea.Batch(folderCommand(m.folders.Init()), sizeCmd)
				}
				m.page, m.showFolders = pageMain, true
			case 2:
				m.page = pagePeers
			case 3:
				m.page = pageSettings
				return m.readHost
			}
		}
	case pagePeers:
		peers := m.visiblePeers()
		if len(peers) == 0 {
			return nil
		}
		i := m.peerIndex(peers)
		switch key {
		case "up", "down":
			m.inspectID = peers[(i+step(key)+len(peers))%len(peers)].ID
		case "enter":
			if m.job().Device(peers[i].ID).ID != "" {
				m.page, m.showFolders = pageMain, false
				m.input.Blur()
				m.deviceID, m.layout, m.transfer = peers[i].ID, transferView, true
			}
		}
	case pageSettings:
		switch key {
		case "d":
			m.page = pageReceiving
			m.receiving = receivingPage{sequence: m.receiving.sequence}
			return m.receiveEdit(dm.DestinationRequest{Action: "list"})
		case "r":
			return m.readHost
		case "s":
			if m.catalogError != nil {
				return nil
			}
			m.page, m.showFolders = pageMain, false
			m.input.Blur()
			return m.key("s")
		}
	}
	return nil
}

func (m model) navigationView() string {
	lines := make([]string, m.height)
	w := m.width
	lines[0] = ends(hot("▞▞ GOSYNC")+"   "+strong(text, clean(m.snap.Device.Name, 26)), dim(version.Label()), w)
	lines[1], lines[m.height-2] = rule(w), rule(w)
	body := lines[2 : m.height-2]
	footer := hints("F2", "Go to", "Esc", "Back", "q", "Detach")
	switch m.page {
	case pageMenu:
		body[1] = hot("  Go to")
		titles := []string{"Downloads", "Folder Transfers", "Peers", "Settings"}
		descriptions := []string{"Search, paste a link or inspect chunks", "Send a folder or manage sync", "See direct and relayed devices", "This device, receiving and search sources"}
		for i, title := range titles {
			row := pad(fmt.Sprintf("  %d   %s", i+1, title), 26) + descriptions[i]
			if m.menuRow == i {
				body[3+2*i] = label(highlight, mint, pad(row, w))
			} else {
				body[3+2*i] = dim(row)
			}
		}
		if m.catalogError != nil {
			body[11] = hot(clean(m.catalogError.Error(), w))
		}
		if m.host.PID > 0 {
			body[len(body)-2] = dim(fmt.Sprintf("  %d downloading   ·   %d mirroring   ·   %d need attention", m.host.Downloads.Active, m.host.Downloads.Mirroring, m.host.Downloads.Attention+m.host.PendingTransfers))
		}
		footer = hints("↑↓", "Choose", "Enter", "Open", "1–4", "Jump", "Esc", "Back")
	case pagePeers:
		body[0] = hot("  Peers")
		peers := m.visiblePeers()
		if len(peers) == 0 {
			body[3] = dim("  No peers yet. Downloads will stay on this device.")
			break
		}
		selected := m.peerIndex(peers)
		limit := len(body) - 7
		start := max(0, selected-limit+1)
		for i := start; i < min(len(peers), start+limit); i++ {
			p := peers[i]
			status := "Direct"
			if p.Mode == "" {
				status = "Relayed"
			}
			if !p.Online {
				status = "Offline"
			}
			row := pad("  "+clean(p.Name, 23), 28) + pad(status, 16) + p.Mode
			if i == selected {
				row = label(highlight, mint, pad(row, w))
			}
			body[i-start+2] = row
		}
		body[len(body)-4] = rule(w)
		p := peers[selected]
		body[len(body)-3] = dim("  Device   ") + clean(p.ID, w-14)
		if m.job().Device(p.ID).ID != "" {
			body[len(body)-2] = dim("  Copy     ") + clean(m.job().Name, w-14)
		}
		footer = hints("↑↓", "Peer", "Enter", "Inspect copy", "F2", "Go to", "Esc", "Back")
	case pageReceiving:
		footer = m.receivingView(body)
	case pageSettings:
		body[0] = hot("  Settings   /   This device")
		if m.hostError != nil {
			body[2] = hot(clean(m.hostError.Error(), w))
			break
		}
		if m.host.PID == 0 {
			body[2] = dim("  Reading peer settings…")
			break
		}
		p := m.host
		security := "Mutual TLS"
		if p.LocalOnly {
			security = "Local downloads only"
		}
		discovery := "Manual addresses"
		if p.Discovery {
			discovery = "Automatic · mDNS"
		}
		for i, r := range [][2]string{
			{"Device", p.Downloads.Device.Name}, {"Security", security}, {"Discovery", discovery},
			{"Host", fmt.Sprintf("%s · PID %d", p.Owner, p.PID)}, {"Receiving", m.snap.Device.Mode},
			{"Downloads", m.snap.Folder}, {"Search sources", fmt.Sprintf("%d of %d enabled", m.settings.EnabledCount(), len(m.settings.Providers))},
		} {
			body[i+2] = dim(pad("  "+r[0], 21)) + clean(r[1], w-22)
		}
		body[10] = rule(w)
		body[12] = dim("  Closing the terminal keeps this peer running.")
		if p.Insecure {
			body[12] = hot("  This workspace uses unauthenticated LAN sync.")
			body[13] = dim("  Use gosync trust init and trust issue to set up a secure workspace.")
			body[14] = dim("  Keep your original configuration until the new peers are verified.")
		} else if p.LocalOnly {
			body[12] = dim("  Only this computer receives downloads.")
			body[13] = dim("  Pair devices in a secure group to enable automatic mirrors.")
		} else if p.LAN != "" {
			body[9] = dim(pad("  Device ID", 21)) + clean(p.Downloads.Device.ID, w-22)
			if p.LAN == "open" {
				body[12] = hot("  Open LAN · nearby GoSync peers can send and receive downloads.")
				body[13] = dim("  For a shared phrase, stop the peer and start with --network -")
			} else {
				body[12] = dim("  Named LAN · peers prove they know the shared phrase.")
			}
			body[14] = dim("  Use an invitation profile for temporary folder transfers.")
		} else if p.Group != "" {
			body[9] = dim(pad("  Trust group", 21)) + clean(p.Group, w-22)
		}
		footer = hints("d", "Destinations", "s", "Sources", "r", "Refresh", "F2", "Go to", "Esc", "Back")
	}
	if m.connectionError != "" {
		lines[m.height-2] = hot(m.connectionError)
	}
	lines[m.height-1] = footer
	return canvas(lines, w)
}
