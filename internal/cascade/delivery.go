package cascade

import (
	"fmt"
	"strings"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	lip "github.com/charmbracelet/lipgloss"
)

func (m model) roleLabel() string {
	if m.interactive() {
		return "Send only"
	}
	if m.snap.Role == peerprofile.Service {
		return "Connected to service"
	}
	return ""
}

func peerRole(p dm.Peer) string {
	switch p.Role {
	case peerprofile.Interactive:
		return "Send only"
	case peerprofile.Service:
		if p.Mode != "" {
			return "Service · " + p.Mode
		}
		return "Service"
	default:
		return p.Mode
	}
}

func (m model) safeToDisconnect() bool {
	if !m.interactive() || m.connectionError != "" || m.busy || m.pendingID != "" {
		return false
	}
	delivered := false
	for _, j := range m.snap.Jobs {
		if j.History || j.State == dm.Canceled {
			continue
		}
		if !terminal(j) {
			return false
		}
		if j.Delivery.Shared {
			if !j.Delivery.Confirmed() {
				return false
			}
			delivered = true
		}
	}
	return delivered
}

func (m model) deliveryLine(j dm.Job, w int) string {
	if j.Origin != m.snap.Device.ID || j.History || j.State == dm.Canceled {
		return ""
	}
	d := j.Delivery
	if !d.Shared {
		if j.State == dm.Complete {
			return dim("Local only · no service copy")
		}
		return ""
	}
	var details []string
	if len(d.Holders) > 0 {
		label := "Verified on " + quantity(len(d.Holders), "service")
		if len(d.Holders) == 1 {
			if name := j.Device(d.Holders[0]).Name; name != "" {
				label = "Verified on " + clean(name, 18)
			}
		}
		details = append(details, label)
	}
	if d.Pending > 0 {
		details = append(details, fmt.Sprintf("%d pending", d.Pending))
	}
	if d.Offline > 0 {
		details = append(details, fmt.Sprintf("%d offline", d.Offline))
	}
	status := ""
	if m.safeToDisconnect() {
		status = strong(mint, "✓ Safe to disconnect")
	} else if terminal(j) && d.Missing > 0 {
		status = hot(fmt.Sprintf("%d awaiting confirmation", d.Missing))
	} else if terminal(j) && len(d.Holders) == 0 {
		status = hot("Service copy unconfirmed")
	}
	if status == "" {
		return dim(strings.Join(details, " · "))
	}
	// Keep the full exit advice visible even beside a long device name.
	space := w - lip.Width(status) - 2
	if len(d.Holders) > 0 && lip.Width(strings.Join(details, " · ")) > space {
		details[0] = fmt.Sprintf("%d verified", len(d.Holders))
	}
	return ends(status, dim(clean(strings.Join(details, " · "), space)), w)
}
