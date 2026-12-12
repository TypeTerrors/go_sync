// Package publish makes a finished file or tree visible without replacing
// a pre-existing destination, even when two writers choose the same name.
package publish

import (
	"os"
	"path/filepath"
	"runtime"
)

// Rename moves a single entry between two open directories. The caller
// must flush data before publishing and sync the directories afterward.
func Rename(from *os.File, src string, to *os.File, dst string) error {
	for _, name := range []string{src, dst} {
		if name == "." || filepath.Base(name) != name || !filepath.IsLocal(name) {
			return os.ErrInvalid
		}
	}
	err := rename(from, src, to, dst)
	runtime.KeepAlive(from)
	runtime.KeepAlive(to)
	return err
}

// Sync persists a change to directory entries where supported.
func Sync(dir *os.File) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return dir.Sync()
}
