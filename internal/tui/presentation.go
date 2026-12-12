package tui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "62", Dark: "111"})
var mutedStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "240", Dark: "245"})
var errorStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "124", Dark: "203"})

func (m model) content() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("GoSync · Transfer Manager") + "\n")
	health := "Connecting to the existing daemon…"
	if m.ready() {
		health = "Connected · " + clean(m.value.Device.Name)
		if m.value.Insecure {
			health += " · Open LAN"
		} else {
			health += " · Mutual TLS"
		}
	} else if !m.lastResponse.IsZero() {
		health = "Unavailable · last snapshot is historical"
	}
	b.WriteString(mutedStyle.Render(health) + "\n\n")
	switch m.page {
	case homePage:
		if p := m.value.Permanent; p != nil && p.Configured {
			state := "stopped"
			if p.Running {
				state = "running"
			}
			b.WriteString("Permanent sync: " + state + " · p Start/stop independently\n\n")
		}
		if receiving := m.value.Receiving; receiving != nil {
			switch receiving.Mode {
			case "automatic":
				b.WriteString("Incoming: automatic · " + clean(receiving.Folder) + "\n")
			case "off":
				b.WriteString("Incoming transfers: disabled\n")
			default:
				b.WriteString("Incoming transfers: manual approval enabled\n")
			}
			if receiving.Error != "" {
				b.WriteString("Incoming attention: " + clean(receiving.Error) + "\n")
			}
			b.WriteString("\n")
		}
		b.WriteString("Temporary folder transfers" + filterNote(m.rows) + "\n")
		if len(m.value.Sessions) == 0 {
			b.WriteString("\nNo transfer sessions yet. Press n to choose a source folder.\n")
		} else {
			b.WriteString(m.rows.View())
		}
		b.WriteString("\nn New transfer · Enter Details · / Search · r Refresh\n")
	case folderPage:
		title := "Choose a source folder"
		if m.acceptingID != "" {
			title = "Choose an empty destination folder"
		}
		b.WriteString(title + "\n")
		if m.acceptingID == "" {
			b.WriteString("Existing files and future changes are included. Empty folders are welcome.\n")
		} else {
			b.WriteString("Only this session may write here; existing content is never silently replaced.\n")
			if m.value.Insecure {
				b.WriteString("Open LAN: sender is unauthenticated; file traffic is unencrypted.\n")
			}
		}
		// Bubbles removes C0/C1 input controls; also hide directional formatting
		// in the rendered copy without modifying the actual selected path.
		input := m.path
		input.SetValue(clean(m.path.Value()))
		b.WriteString(input.View() + "\n\n" + m.directories.View() + "\n")
		b.WriteString("Enter Open/use · Ctrl+S Use current · Tab Type path\n")
		if m.pathFocused {
			b.WriteString("Enter Choose typed folder · Ctrl+N Create typed folder · Esc Browse\n")
		} else {
			b.WriteString("← Parent · Esc Back\n")
		}
	case peersPage:
		b.WriteString("Select receiving computers" + filterNote(m.peers) + "\nSource: " + clean(m.source) + "\n\n")
		if len(m.value.Peers) == 0 {
			b.WriteString("No receivers discovered yet. Open GoSync on the other computer.\n")
		} else {
			b.WriteString(m.peers.View())
		}
		b.WriteString(fmt.Sprintf("\n%d selected · Space Toggle · / Search · Enter Review", len(m.selectedPeers())))
		if m.peers.FilterState() == list.Unfiltered {
			b.WriteString(" · Esc Back")
		}
		b.WriteString("\n")
	case reviewPage:
		b.WriteString("Review transfer\n\nSource: " + clean(m.source) + "\n")
		manual := false
		for _, id := range m.selectedPeers() {
			p := m.peerCache[id]
			name := p.Name
			if name == "" {
				name = id
			}
			b.WriteString("  → " + clean(name) + " · " + receiveDescription(p) + "\n")
			manual = manual || p.ReceiveMode == "" || p.ReceiveMode == "manual"
		}
		b.WriteString("\nOne-way copy. Originals remain on this computer.\n")
		if manual {
			b.WriteString("Selected manual receivers require approval. Update older peers or\nenable automatic receiving to send without visiting them.\n")
		} else {
			b.WriteString("Receivers start automatically in a separate folder for this transfer.\nNo receiving window or approval is needed.\n")
		}
		if m.value.Insecure {
			b.WriteString("\nLAN mode: peers are unauthenticated and traffic is unencrypted.\nUse only a LAN you trust. Secured configurations are never downgraded.\n")
		}
		b.WriteString("\nEnter Start transfer · Esc Back\n")
	case detailPage:
		if s, ok := m.current(); ok {
			b.WriteString(clean(s.Label) + "\nSession: " + clean(s.ID) + "\n")
			b.WriteString("State: " + clean(s.State) + " · " + clean(s.Role) + "\nFolder: " + clean(s.Folder) + "\n")
			if s.Source.Name != "" {
				b.WriteString("Source computer: " + clean(s.Source.Name) + "\n")
			}
			b.WriteString(fmt.Sprintf("\nTracked entries: %d · Snapshot bytes: %s\n", s.Files, bytesText(float64(s.Bytes))))
			b.WriteString("Payload received: " + bytesText(float64(s.Metrics.PayloadReceived)) + " · sent: " + bytesText(float64(s.Metrics.PayloadSent)) + "\n")
			if m.ready() {
				if r, ok := m.rates[s.ID]; ok {
					b.WriteString("↓ " + bytesText(r.received) + "/s   ↑ " + bytesText(r.sent) + "/s\n")
				} else {
					b.WriteString("Transfer rates: waiting for comparable counter snapshots\n")
				}
			}
			b.WriteString("Payload includes attempts; it is not a completion percentage.\n")
			for _, p := range s.Participants {
				b.WriteString("\n  " + clean(p.Peer.Name) + " · " + clean(p.State))
				if p.Destination != "" {
					b.WriteString(" · " + clean(p.Destination))
				}
				if p.Error != "" {
					b.WriteString("\n    " + clean(p.Error))
				}
				if p.Receipt != "" {
					b.WriteString(" · final receipt verified")
				}
				b.WriteString("\n")
			}
			if s.FinalDigest != "" {
				b.WriteString("\nFinal manifest: " + clean(s.FinalDigest) + "\n")
			}
			if s.Error != "" {
				b.WriteString("\nAttention: " + clean(s.Error) + "\n")
			}
			if s.State == "complete" {
				b.WriteString("\nComplete · the declared final manifest was verified.\n")
			} else if s.Role == "receive" && s.Folder == "" && s.State == "offered" {
				if m.manualReceiving() {
					b.WriteString("\na Choose destination and accept · c Decline\n")
				} else if m.value.Receiving.Mode == "automatic" {
					b.WriteString("\nWaiting for automatic receiving. The sender retries when capacity\nand the incoming folder are ready. No approval is needed.\nc Cancel\n")
				} else {
					b.WriteString("\nIncoming receiving is disabled in Settings.\nc Decline\n")
				}
			} else {
				var actions []string
				if s.Role == "send" && s.State != "canceled" {
					actions = append(actions, "f Finish and verify")
				}
				if s.State != "canceled" {
					actions = append(actions, "c Cancel")
				}
				if canResume(s) {
					actions = append(actions, "r Resume/retry")
				}
				b.WriteString("\n" + strings.Join(actions, " · ") + "\n")
				if s.Role == "receive" {
					b.WriteString("The source chooses when to finish.\n")
				}
			}
		} else {
			b.WriteString("Session is not in this daemon's current snapshot.\n")
		}
		b.WriteString("Esc All sessions\n")
	case confirmPage:
		if m.confirmAction == "permanent" {
			verb := "Stop"
			if m.permanentRunning {
				verb = "Start"
			}
			b.WriteString(verb + " permanent folder synchronization?\n\nTemporary transfer sessions and this daemon keep running.\nThis does not change the login setting.\n")
		} else if m.confirmAction == "finish" {
			b.WriteString("Finish and verify this session?\n\nFinish the download in its application first. GoSync will verify\nthe final manifest at every selected receiver. Further source\nchanges invalidate that completion attempt.\n")
		} else {
			b.WriteString("Cancel this session?\n\nFiles remain in place. This stops this session only and preserves\nits resume record. Other jobs and permanent sync keep running.\n")
		}
		b.WriteString("\nEnter Confirm · Esc Back\n")
	}
	if m.busy {
		b.WriteString("\n" + m.spinner.View() + " Working…\n")
	}
	if m.notice != "" {
		b.WriteString("\n" + mutedStyle.Render(clean(m.notice)) + "\n")
	}
	if m.problem != "" {
		b.WriteString("\n" + errorStyle.Render(clean(m.problem)) + "\n")
	}
	return b.String()
}

func filterNote(l list.Model) string {
	if l.FilterState() != list.FilterApplied {
		return ""
	}
	return " · " + ansi.Truncate(clean(l.FilterValue()), 18, "…") + " · Esc Clear filter"
}

func (m model) bodyHeight() int { return max(3, m.height-5) }
func (m model) contentLines() []string {
	return strings.Split(lipgloss.NewStyle().Width(max(20, m.width-4)).Render(m.content()), "\n")
}
func (m model) View() string {
	width := max(20, m.width-4)
	lines := m.contentLines()
	height := m.bodyHeight()
	start := min(m.scroll, max(0, len(lines)-height))
	body := strings.Join(lines[start:min(len(lines), start+height)], "\n")
	// Reserve a fixed footer independently of body length or scroll position.
	body = lipgloss.NewStyle().Width(width).Height(height).Render(body)
	hint := ""
	if len(lines) > height {
		hint = fmt.Sprintf("PgUp/PgDn · %d–%d/%d", start+1, min(len(lines), start+height), len(lines))
	}
	foot := ansi.Truncate("q / Ctrl+C Detach · transfers keep running · F2 Go to", width, "…")
	foot += "\n" + versionFooter(width, hint, clean(m.buildVersion))
	return lipgloss.NewStyle().Padding(1, 2).Render(body + "\n\n" + mutedStyle.Render(foot))
}

func versionFooter(width int, hint, tag string) string {
	tag = ansi.Truncate(tag, width, "…")
	available := width - ansi.StringWidth(tag)
	if hint != "" && ansi.StringWidth(hint)+1 > available {
		hint = "PgUp/PgDn"
	}
	if ansi.StringWidth(hint)+1 > available {
		hint = ""
	}
	return hint + strings.Repeat(" ", max(0, available-ansi.StringWidth(hint))) + tag
}

// Never let peer-controlled names, paths or errors emit terminal control codes.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, ansi.Strip(s))
}
func shortID(s string) string {
	if len(s) > 10 {
		return s[:10]
	}
	return s
}
func bytesText(n float64) string {
	if n < 1024 {
		return fmt.Sprintf("%.0f B", n)
	}
	for _, unit := range []string{"KiB", "MiB", "GiB", "TiB"} {
		n /= 1024
		if n < 1024 || unit == "TiB" {
			return fmt.Sprintf("%.1f %s", n, unit)
		}
	}
	return "0 B"
}
