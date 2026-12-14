package main

import (
	"fmt"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/charmbracelet/x/ansi"
)

// Human-readable summaries are used only for interactive output. Piping or
// redirecting the command still gives the full machine-readable response.
func shortText(s string, width int) string {
	return ansi.Truncate(catalog.Clean(s), width, "…")
}

func displayBytes(n int64) string {
	if n < 0 {
		return "unknown size"
	}
	for i, unit := range []string{"TiB", "GiB", "MiB", "KiB"} {
		scale := int64(1) << ((4 - i) * 10)
		if n >= scale {
			return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/float64(scale)), ".0") + " " + unit
		}
	}
	return fmt.Sprintf("%d B", n)
}

func peerSummary(s peerStatus) string {
	var b strings.Builder
	location := catalog.Clean(s.Profile)
	if s.Config != "" {
		location = catalog.Clean(s.Config)
	}
	if location == "" {
		location = catalog.Clean(s.StateDir)
	}
	if !s.Running {
		fmt.Fprintf(&b, "GoSync  ·  Stopped\nProfile      %s\n", location)
		switch {
		case s.Config != "" || s.Profile == "":
			b.WriteString("Start the daemon or service that owns this workspace.\n")
		case s.ManuallyStopped:
			b.WriteString("Stopped by request. Run gosync --service or choose Start GoSync in the tray.\n")
		default:
			b.WriteString("Run gosync --mode=terminal to send or gosync --service to receive.\n")
		}
		return b.String()
	}
	a := s.Downloads
	fmt.Fprintf(&b, "GoSync  ·  Running  ·  PID %d  ·  %s\n", s.PID, catalog.Clean(s.Owner))
	if s.Role == peerprofile.Interactive {
		fmt.Fprintf(&b, "Role         Send only  ·  %s  ·  ends with the last terminal\n", countLabel(s.Terminals, "terminal"))
	} else if s.Role != "" {
		fmt.Fprintf(&b, "Role         %s\n", catalog.Clean(s.Role))
	}
	fmt.Fprintf(&b, "Device       %s  ·  %s\n", shortText(a.Device.Name, 23), a.Device.ID)
	fmt.Fprintf(&b, "Profile      %s\n", location)
	network := "Direct addresses"
	if s.Discovery {
		network = "mDNS discovery"
	}
	if s.LAN == "open" {
		network = "Open LAN · automatic downloads"
		if s.Role == peerprofile.Interactive {
			network = "Open LAN · nearby services can receive your files"
		}
	} else if s.LAN == "named" {
		network = "Named LAN · shared phrase"
	} else if s.LAN == "yolo" {
		network = "YOLO · group members can browse folders and change receiving settings"
	}
	if s.LocalOnly {
		network = "Local only"
	}
	if s.Insecure {
		network = "Legacy workspace · downloads stay local"
	}
	online := 0
	for _, p := range a.Peers {
		if p.Online {
			online++
		}
	}
	fmt.Fprintf(&b, "Network      %s  ·  %d online\n", network, online)
	if s.LANInterface != "" {
		fmt.Fprintf(&b, "Interface    %s  ·  %s\n", catalog.Clean(s.LANInterface), catalog.Clean(s.LANAddress))
	}
	fmt.Fprintf(&b, "Receiving    %s  ·  %s\n", catalog.Clean(a.Device.Mode), catalog.Clean(a.Folder))
	fmt.Fprintf(&b, "Downloads    %d active  ·  %d mirroring  ·  %d need attention\n", a.Active, a.Mirroring, a.Attention)
	for _, j := range a.Jobs[:min(4, len(a.Jobs))] {
		fmt.Fprintf(&b, "  %-30s  %-17s  %s\n", shortText(j.Name, 30), catalog.Clean(j.State), displayBytes(j.Bytes))
		if j.Delivery.Shared {
			copyStatus := "Service copy unconfirmed"
			if n := len(j.Delivery.Holders); n > 0 {
				copyStatus = "Verified on " + countLabel(n, "service")
			}
			if j.Delivery.Missing > 0 {
				copyStatus += fmt.Sprintf(" · %d awaiting confirmation", j.Delivery.Missing)
			}
			fmt.Fprintf(&b, "    %s · %d pending · %d offline\n", copyStatus, j.Delivery.Pending, j.Delivery.Offline)
		}
	}
	sync := "unconfigured"
	if s.Permanent != nil && s.Permanent.Configured {
		sync = "paused"
		if s.Permanent.Running {
			sync = "running"
		}
	}
	fmt.Fprintf(&b, "Folders      %d active  ·  %d pending  ·  permanent sync %s\n", s.ActiveTransfers, s.PendingTransfers, sync)
	return b.String()
}

func countLabel(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

func downloadSummary(s dm.Snapshot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "GoSync  ·  %s  ·  %s\n", shortText(s.Device.Name, 25), s.Device.ID)
	fmt.Fprintf(&b, "Inbox  ·  %s\n", catalog.Clean(s.Folder))
	if s.Role == peerprofile.Interactive {
		b.WriteString("Send only · downloads started on other devices stay there.\n")
	}
	if s.LAN == "open" && s.Role == peerprofile.Interactive {
		b.WriteString("Open LAN · nearby services can receive your files.\n")
	} else if s.LAN == "open" {
		b.WriteString("Open LAN · nearby GoSync devices can send and receive downloads.\n")
	} else if s.LAN == "named" {
		b.WriteString("Named LAN · shared phrase required.\n")
	} else if s.LAN == "yolo" {
		b.WriteString("YOLO · group members can browse folders and change receiving settings.\n")
	}
	for _, p := range s.Peers {
		state := p.Mode
		if state == "" {
			state = "connected"
		}
		if p.Role == peerprofile.Interactive {
			state = "Send only"
		}
		if !p.Online {
			state = "offline"
		}
		fmt.Fprintf(&b, "  %-22s  %-12s  %s\n", shortText(p.Name, 22), catalog.Clean(state), p.ID)
	}
	if len(s.Jobs) == 0 {
		b.WriteString("\nNo downloads yet.\n")
	}
	for _, j := range s.Jobs {
		fmt.Fprintf(&b, "\n%s  ·  %s  ·  %s of %s\n", shortText(j.Name, 30), catalog.Clean(j.State), displayBytes(j.Device(s.Device.ID).Bytes), displayBytes(j.Total))
		fmt.Fprintf(&b, "  Job      %s\n", j.ID)
		if j.Path != "" {
			fmt.Fprintf(&b, "  File     %s\n", catalog.Clean(j.Path))
		}
		if j.Folder != "" && (j.Path == "" || j.MovingPublished) {
			fmt.Fprintf(&b, "  Save to  %s\n", catalog.Clean(j.Folder))
		}
		if j.Error != "" {
			fmt.Fprintf(&b, "  Notice   %s\n", shortText(j.Error, 80))
		}
	}
	return b.String()
}

func searchSummary(results []catalog.Result) string {
	if len(results) == 0 {
		return "No matching results.\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%-34s  %-16s  %12s  %7s\n", "TITLE", "SOURCE", "SIZE", "SEEDS")
	for _, r := range results {
		seeds := "—"
		if r.Seeds >= 0 {
			seeds = fmt.Sprint(r.Seeds)
		}
		fmt.Fprintf(&b, "%-34s  %-16s  %12s  %7s\n", shortText(r.Title, 34), shortText(r.Provider, 16), displayBytes(r.Size), seeds)
	}
	b.WriteString("\nUse --json for full results and links.\n")
	return b.String()
}
