// Package pathguard checks physical locations before writing private data.
package pathguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Within reports whether name is base or below it. Both paths may be new.
// Comparing path strings alone misses spelling aliases on case-insensitive
// volumes and two mount points for the same directory.
func Within(base, name string) (bool, error) {
	root, missing, err := existing(base)
	if err != nil {
		return false, err
	}
	target, suffix, err := existing(name)
	if err != nil {
		return false, err
	}
	ref, err := os.Stat(root)
	if err != nil {
		return false, err
	}
	// If base doesn't exist yet, both paths must start in the same
	// existing directory. Avoid ambiguous spellings until it is created.
	if len(missing) > 0 {
		if len(suffix) < len(missing) {
			return false, nil
		}
		for i, part := range missing {
			if !strings.EqualFold(norm.NFC.String(part), norm.NFC.String(suffix[i])) {
				return false, nil
			}
		}
	} else if nested, err := nestedMount(root, target); err != nil || nested {
		return nested, err
	}
	for {
		info, err := os.Stat(target)
		if err != nil {
			return false, err
		}
		if os.SameFile(ref, info) {
			return true, nil
		}
		parent := filepath.Dir(target)
		if len(missing) > 0 || parent == target {
			return false, nil
		}
		target = parent
	}
}

// Resolve returns an absolute physical path, allowing a not-yet-created
// suffix. It does not create any directories or accept dangling symlinks.
func Resolve(name string) (string, error) {
	root, missing, err := existing(name)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.Join(missing...)), nil
}

// existing resolves the longest existing prefix. Treat a dangling symlink
// as an error, not as an ordinary path that can safely be created later.
func existing(name string) (string, []string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", nil, err
	}
	var suffix []string
	for {
		_, err := os.Lstat(abs)
		if err == nil {
			real, err := filepath.EvalSymlinks(abs)
			if err != nil {
				return "", nil, fmt.Errorf("resolve %s: %w", abs, err)
			}
			slices.Reverse(suffix)
			return real, suffix, nil
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(abs) == abs {
			return "", nil, err
		}
		suffix = append(suffix, filepath.Base(abs))
		abs = filepath.Dir(abs)
	}
}
