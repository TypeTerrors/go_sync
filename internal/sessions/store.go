package sessions

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/protobuf/proto"
)

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func validHex(s string, n int) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == n && hex.EncodeToString(b) == s
}
func writeJSON(name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".session-write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(data, '\n')); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), name); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(name))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
func canonicalDirectory(name string, create bool) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("choose a folder")
	}
	absolute, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	if create {
		if err = os.MkdirAll(absolute, 0755); err != nil {
			return "", err
		}
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("choose a directory, not a file")
	}
	return filepath.Clean(absolute), nil
}
func overlaps(a, b string) bool {
	for _, pair := range [][2]string{{a, b}, {b, a}} {
		rel, err := filepath.Rel(pair[0], pair[1])
		if err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}
func manifestDigest(list *pb.FileList) (string, int, int64, error) {
	cloned := proto.Clone(list).(*pb.FileList)
	sort.Slice(cloned.Files, func(i, j int) bool { return cloned.Files[i].FileName < cloned.Files[j].FileName })
	raw, err := (proto.MarshalOptions{Deterministic: true}).Marshal(cloned)
	if err != nil {
		return "", 0, 0, err
	}
	sum := sha256.Sum256(raw)
	var count int
	var size int64
	for _, entry := range cloned.Files {
		if !entry.IsDeleted {
			count++
			if !entry.IsDirectory {
				size += entry.FileSize
			}
		}
	}
	return hex.EncodeToString(sum[:]), count, size, nil
}

// Resolve existing ancestors before creating anything, so rejected overlap
// requests cannot create directories inside a permanent folder or private state.
func canonicalSelection(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("choose a folder")
	}
	absolute, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	ancestor := absolute
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(ancestor)
		if err == nil {
			info, err := os.Stat(resolved)
			if err != nil {
				return "", err
			}
			if !info.IsDir() {
				return "", fmt.Errorf("choose a directory, not a file")
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return "", err
		}
		suffix = append(suffix, filepath.Base(ancestor))
		ancestor = parent
	}
}
