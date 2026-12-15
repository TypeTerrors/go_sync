package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/downloads"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
)

// Only enumerate the ordinary downloads slot and the private profile-N
// directories created by setup. Never search the user's filesystem or turn
// an unrelated folder, incomplete draft or workspace into a downloads peer.
func downloadSlot(name string) bool {
	suffix, ok := strings.CutPrefix(name, "profile-")
	return name == "cascade" || ok && suffix != "" && strings.Trim(suffix, "0123456789") == ""
}

// Older releases take a state lock but no machine lock. Cover a still-running
// downloads host during an upgrade without scanning arbitrary profile paths
// or confusing the stale socket of a crashed host with another running peer.
func runningSlots(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var slots []string
	for _, e := range entries {
		if !e.IsDir() || !downloadSlot(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		inUse, err := control.StateInUse(filepath.Join(path, "state"))
		if err != nil {
			return nil, err
		}
		if inUse {
			slots = append(slots, path)
		}
	}
	return slots, nil
}

func reserveHost() (*os.File, error) {
	guard, err := peerprofile.HoldHost()
	if err != nil {
		return nil, err
	}
	// A headless daemon with an explicit config may have no home directory.
	if dir, err := peerprofile.Dir(); err == nil {
		running, err := runningSlots(dir)
		if err != nil || len(running) != 0 {
			guard.Close()
			if err != nil {
				return nil, fmt.Errorf("check existing GoSync service: %w", err)
			}
			return nil, peerprofile.ErrHostRunning
		}
	}
	return guard, nil
}

func describeDownload(dir, path string) (cascade.SavedProfile, error) {
	var info cascade.SavedProfile
	unavailable := errors.New("saved downloads profile is unavailable")
	if filepath.Dir(path) != dir || !downloadSlot(filepath.Base(path)) {
		return info, unavailable
	}
	p := downloadProfile(path)
	for _, name := range []string{"", "group", "group/identity"} {
		if st, err := os.Lstat(p.path(name)); err != nil || !st.IsDir() {
			return info, unavailable
		}
	}
	for _, name := range []string{"host-options.json", "group/identity/peer.pem", "group/identity/peer-key.pem", "group/identity/ca.pem", "group/lan.json"} {
		st, err := os.Lstat(p.path(name))
		if name == "group/lan.json" && os.IsNotExist(err) {
			continue
		}
		if err != nil || !st.Mode().IsRegular() {
			return info, unavailable
		}
	}
	pair, err := tls.LoadX509KeyPair(p.path("group/identity/peer.pem"), p.path("group/identity/peer-key.pem"))
	if err != nil {
		return info, unavailable
	}
	digest := sha256.Sum256(pair.Certificate[0])
	info.ID = fmt.Sprintf("%x", digest[:16])
	lan, err := p.networkSettings()
	if err != nil {
		return info, unavailable
	}
	// Interpret saved flags like the host, without initializing a group or
	// opening a socket. Never return raw options or credentials to the TUI.
	o, err := parseDownloadOptions([]string{"host", "--profile", path})
	if err != nil {
		return info, unavailable
	}
	info.Folder = o.folder
	if info.Folder == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return info, err
		}
		info.Folder = filepath.Join(home, "Downloads", "GoSync")
	}
	info.Selection = peerprofile.Selection{Profile: path, Launch: peerprofile.Interactive}
	if st, err := os.Lstat(p.path("state", "stopped.json")); err == nil && st.Mode().IsRegular() {
		info.Stopped = true
	} else if !os.IsNotExist(err) {
		return info, unavailable
	}
	info.Preset, info.Trust = cascade.Cascade, "Invitation group"
	switch {
	case o.localOnly || lan != nil && o.noMDNS:
		info.Preset, info.Trust = cascade.Solo, "Sharing off"
	case lan != nil && lan.Mode == "open":
		info.Trust = cascade.OpenLAN
	case lan != nil && lan.Mode == "yolo":
		info.Trust = cascade.YOLO
	case lan != nil:
		info.Trust = cascade.NamedLAN
	}
	if o.sendOnly && info.Trust != cascade.YOLO {
		return info, unavailable
	}
	if info.Preset == cascade.Cascade && !o.sendOnly && (info.Trust == cascade.YOLO || o.prefs["receive-mode"] == "automatic" || o.prefs["receive-mode"] == "manual") {
		info.Receive, info.Launch = o.mode, peerprofile.Service
	}
	mode, folder, err := downloads.SavedReceiving(path)
	if err != nil {
		return info, unavailable
	}
	if mode != "" && info.Launch == peerprofile.Service {
		info.Receive = mode
	}
	if folder != "" {
		info.Folder = folder
	}
	return info, nil
}

func savedDownloads(dir string) ([]cascade.SavedProfile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	current, _ := peerprofile.Resolve(dir)
	running := runningDownload(context.Background(), dir)
	var list []cascade.SavedProfile
	for _, e := range entries {
		if !e.IsDir() || !downloadSlot(e.Name()) {
			continue
		}
		info, err := describeDownload(dir, filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		info.Default = info.Profile == current.Profile
		info.Current = running
		list = append(list, info)
	}
	return list, nil
}

// Recheck the reviewed identity and sharing policy under the launch lock.
// A stale confirmation must never enable another network or receiving mode.
func checkDownload(dir string, picked cascade.SavedProfile) error {
	picked.Default = false
	picked.Current = cascade.RunningPeer{}
	picked.StopCurrent = false
	current, err := describeDownload(dir, picked.Profile)
	if err != nil || current != picked {
		return errors.New("saved profile changed or is unavailable, review it again in setup")
	}
	return nil
}

// The host may already be running with different options. A healthy socket
// alone doesn't establish that this is the identity and network just shown.
func checkSelectedHost(p cascade.SavedProfile, host peerStatus) error {
	match := p.ID == host.Downloads.Device.ID && !host.Insecure
	switch {
	case p.Preset == cascade.Solo:
		match = match && host.LocalOnly
	case p.Trust == cascade.OpenLAN:
		match = match && !host.LocalOnly && host.LAN == "open" && host.Discovery
	case p.Trust == cascade.NamedLAN:
		match = match && !host.LocalOnly && host.LAN == "named" && host.Discovery
	case p.Trust == cascade.YOLO:
		match = match && !host.LocalOnly && host.LAN == "yolo" && host.Discovery
		if p.Receive == "" {
			match = match && host.Role == peerprofile.Interactive && host.Downloads.Device.Mode == "off"
		}
	default:
		match = match && !host.LocalOnly && host.LAN == ""
	}
	if !match {
		return errors.New("the running peer differs from the reviewed profile, check Connection details")
	}
	return nil
}
