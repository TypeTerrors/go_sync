package main

import (
	"crypto/hmac"
	"os"
	"path/filepath"

	"github.com/TypeTerrors/go_sync/internal/downloads"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
)

// The host lock spans this snapshot and the entire service lifetime.
// An old profile can finish jobs between saving a draft and switching.
// Recheck on every start, including a return to a previously saved profile.
func (o downloadOptions) priorJobs() (downloads.PriorJobs, error) {
	dir, err := peerprofile.Dir()
	path := string(o.profile)
	if o.sendOnly || err != nil || filepath.Dir(path) != dir || !downloadSlot(filepath.Base(path)) {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	current, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer current.Close()
	mode, key := profileGroup(current)
	// A verified --network selection can replace Open LAN. The host saves
	// the new group only after the download manager has successfully opened.
	if len(o.networkKey) != 0 {
		mode, key = passwordMode(o.yolo), o.networkKey
	}
	if mode == "" {
		return nil, nil
	}
	prior := make(downloads.PriorJobs)
	for _, e := range entries {
		if !e.IsDir() || e.Name() == filepath.Base(path) || !downloadSlot(e.Name()) {
			continue
		}
		other, err := os.OpenRoot(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if st, err := other.Lstat("host-options.json"); err == nil && st.Mode().IsRegular() {
			if m, k := profileGroup(other); m == mode && hmac.Equal(key, k) {
				prior.Include(other)
			}
		}
		other.Close()
	}
	return prior, nil
}

// Compare the actual group, never a display name, folder or the type of
// password alone. Invitations share a CA. No device private key is needed.
func profileGroup(profile *os.Root) (string, []byte) {
	if st, err := profile.Lstat("group"); err != nil || !st.IsDir() {
		return "", nil
	}
	name := filepath.Join("group", "lan.json")
	st, err := profile.Lstat(name)
	invited := os.IsNotExist(err)
	if invited {
		if dir, err := profile.Lstat(filepath.Join("group", "identity")); err != nil || !dir.IsDir() {
			return "", nil
		}
		name = filepath.Join("group", "identity", "ca.pem")
		st, err = profile.Lstat(name)
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return "", nil
	}
	data, err := profile.ReadFile(name)
	if err != nil || len(data) == 0 {
		return "", nil
	}
	if invited {
		return "invitation", data
	}
	lan, err := decodeLANSettings(data)
	if err != nil {
		return "", nil
	}
	return lan.Mode, lan.Key
}
