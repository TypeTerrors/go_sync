package publish

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
)

// Directory builds a private tree beside output. Its final name becomes
// visible only after build and all flushes have succeeded. The parent
// must already exist. Never create an absent storage location.
func Directory(output, prefix string, build func(*os.Root) error) error {
	output = filepath.Clean(output)
	name := filepath.Base(output)
	parent, err := os.OpenRoot(filepath.Dir(output))
	if err != nil {
		return err
	}
	defer parent.Close()
	if _, err := parent.Lstat(name); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return &os.PathError{Op: "create", Path: output, Err: os.ErrExist}
	}
	tmp := prefix + rand.Text()
	if err := parent.Mkdir(tmp, 0700); err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			parent.RemoveAll(tmp)
		}
	}()
	root, err := parent.OpenRoot(tmp)
	if err != nil {
		return err
	}
	err = build(root)
	if err == nil {
		err = SyncDirectory(root, ".")
	}
	if closeErr := root.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	dir, err := parent.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := Rename(dir, tmp, dir, name); err != nil {
		return err
	}
	published = true
	if err := Sync(dir); err != nil {
		return fmt.Errorf("published %s but parent directory sync failed: %w", output, err)
	}
	return nil
}

// SyncDirectory persists names under a staged directory before its parent
// is published. Writers remain responsible for flushing the file contents.
func SyncDirectory(root *os.Root, name string) error {
	dir, err := root.Open(name)
	if err != nil {
		return err
	}
	defer dir.Close()
	return Sync(dir)
}
