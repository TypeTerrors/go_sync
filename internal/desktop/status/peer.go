package status

import (
	"fmt"
	"time"

	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/telemetry"
)

// WithPeer uses the host's liveness independently of folder telemetry.
// Download peer IDs are authenticated certificate fingerprints. Folder node
// IDs are a separate namespace, so never add the two device counts together.
func (m Model) WithPeer(a control.Activity, now time.Time) Model {
	age := now.Sub(a.Updated)
	if a.PID == 0 || age > HeartbeatLimit || age < -time.Second {
		return m
	}
	folderLive := m.Fresh && m.Snapshot.PID == a.PID && a.Permanent != nil && a.Permanent.Running
	if !folderLive {
		m = Model{Snapshot: telemetry.StatusSnapshot{PID: a.PID, NodeID: a.Downloads.Device.ID, Generation: "peer", Running: true},
			Health: Idle, Title: "Peer ready", Detail: "Running independently of the terminal and tray."}
	}
	m.Snapshot.Updated = a.Updated
	m.Fresh, m.Peer = true, &a
	m.Managed = a.Owner == "detached" || a.Owner == "service" || m.Managed
	m.Transfers += a.Downloads.Active + a.ActiveTransfers
	if !folderLive || len(a.Downloads.Peers) > 0 {
		m.Peers, m.KnownPeers = 0, len(a.Downloads.Peers)
		for _, p := range a.Downloads.Peers {
			if p.Online {
				m.Peers++
			}
		}
	}
	m.Rates.Receive += float64(a.Downloads.Down)
	m.Rates.Send += float64(a.Downloads.Up)
	m.Rates.Valid = true
	// A periodic folder scan may lag a newly started host. The local
	// control socket is authoritative about whether sync was paused.
	folderWaiting := m.Title == "Waiting for peers"
	if !folderLive || m.Health == Idle || m.Health == Syncing || m.Title == "Running externally" || folderWaiting {
		switch {
		case a.Downloads.Attention+a.PendingTransfers > 0:
			m.Health, m.Title = Warning, "Needs attention"
		case m.Transfers > 0 || a.Downloads.Mirroring > 0:
			m.Health, m.Title = Syncing, "Transferring"
		case folderWaiting && m.Peers > 0:
			m.Title = "Folder sync waiting for peers"
		case a.Permanent != nil && a.Permanent.Running:
			if !folderLive {
				m.Title = "Waiting for folder status"
			}
		case a.Permanent != nil && a.Permanent.Configured:
			m.Title = "Peer ready · sync paused"
		case a.LocalOnly:
			m.Title = "Local downloads only"
		}
		m.Detail = fmt.Sprintf("%d downloading · %d mirroring · %d need attention", a.Downloads.Active, a.Downloads.Mirroring, a.Downloads.Attention+a.PendingTransfers)
	}
	return m
}
