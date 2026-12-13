package publish

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// MoveFile does not replace a destination that appeared during extraction.
func rename(from *os.File, src string, to *os.File, dst string) error {
	oldPath, err := windows.UTF16PtrFromString(filepath.Join(from.Name(), src))
	if err != nil {
		return err
	}
	newPath, err := windows.UTF16PtrFromString(filepath.Join(to.Name(), dst))
	if err != nil {
		return err
	}
	return windows.MoveFile(oldPath, newPath)
}
