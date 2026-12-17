package downloads

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// PriorJobs is a read-only admission filter once the host starts. A new
// profile must neither fetch a finished job again nor claim to hold it.
// Keep these IDs out of the new profile's jobs, receipts and forgotten.json.
type PriorJobs map[string]bool

// Include reads only private GoSync records, never an inbox, payload or proof
// file. The job's signing key follows it through every relay. A new download
// gets a new key even when its name, URL and content are identical.
func (prior PriorJobs) Include(profile *os.Root) {
	dir := filepath.Join("state", "downloads")
	for _, name := range []string{"state", dir} {
		if st, err := profile.Lstat(name); err != nil || !st.IsDir() {
			return
		}
	}
	root, err := profile.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	// On Go 1.25 DirEntry.Info can resolve relative to the working
	// directory for a nested Root. Resolve each name through root instead.
	d, err := root.Open(".")
	if err != nil {
		return
	}
	names, err := d.Readdirnames(-1)
	d.Close()
	if err != nil {
		return
	}
	for _, name := range names {
		id, ok := strings.CutSuffix(name, ".json")
		if !ok || id != "forgotten" && !validID(id) {
			continue
		}
		// Allow room for an indented manifest, routes and checkpoints.
		st, err := root.Lstat(name)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 4*maxHeader {
			continue
		}
		data, err := root.ReadFile(name)
		if err != nil {
			continue
		}
		if id == "forgotten" {
			var forgotten map[string]bool
			if json.Unmarshal(data, &forgotten) != nil {
				continue
			}
			for job, skip := range forgotten {
				if skip && validID(job) {
					prior[job] = true
				}
			}
		} else if alreadyPublished(id, data) {
			prior[id] = true
		}
	}
}

func alreadyPublished(id string, data []byte) bool {
	// Omit source URLs, per-job private keys, routes and local folder paths.
	var saved struct {
		Header    manifest
		Signature []byte
		State     string
		FinalName string
		Private   bool
		Move      *struct{ Published bool }
	}
	if json.Unmarshal(data, &saved) != nil || saved.Private ||
		saved.State != dm.Complete && (saved.Move == nil || !saved.Move.Published) {
		return false
	}
	return validOutputName(saved.FinalName) && len(saved.Header.Digest) == sha256.Size &&
		fingerprint(saved.Header.Key) == id && saved.Header.validStoredSignature(saved.Signature)
}
