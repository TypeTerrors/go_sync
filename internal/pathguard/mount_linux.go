package pathguard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Two bind mounts may expose a workspace and just one subdirectory of
// it. Neither mount point is then an ancestor of the other in this namespace.
// Only read mountinfo when the kernel identifies distinct mounts of one device.
func nestedMount(base, name string) (bool, error) {
	var a, b unix.Statx_t
	for _, item := range []struct {
		path string
		st   *unix.Statx_t
	}{{base, &a}, {name, &b}} {
		err := unix.Statx(unix.AT_FDCWD, item.path, 0, unix.STATX_MNT_ID, item.st)
		if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.EPERM) ||
			(err == nil && item.st.Mask&unix.STATX_MNT_ID == 0) {
			// Older kernels cannot report mount IDs. The caller still
			// compares directory identities along the visible path.
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	if a.Mnt_id == b.Mnt_id || a.Dev_major != b.Dev_major || a.Dev_minor != b.Dev_minor {
		return false, nil
	}
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return false, err
	}
	table := string(data)
	root, err := devicePath(table, a.Mnt_id, base)
	if err != nil {
		return false, err
	}
	target, err := devicePath(table, b.Mnt_id, name)
	if err != nil {
		return false, err
	}
	// When two views of a case-insensitive volume use different spellings
	// of a parent, require it to be unambiguous across the mount boundary.
	rel, err := filepath.Rel(strings.ToLower(root), strings.ToLower(target))
	return filepath.IsLocal(rel), err
}

// Linux encodes whitespace and backslashes in the root and mount point
// fields. Only compare these names. Never open a path from mountinfo.
var unescapeMount = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

func devicePath(table string, id uint64, name string) (string, error) {
	prefix := strconv.FormatUint(id, 10) + " "
	for line := range strings.SplitSeq(table, "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		fields := strings.SplitN(line, " ", 6)
		if len(fields) < 5 {
			break
		}
		root, point := unescapeMount.Replace(fields[3]), unescapeMount.Replace(fields[4])
		rel, err := filepath.Rel(point, name)
		if err != nil || !filepath.IsLocal(rel) {
			break
		}
		return filepath.Join(root, rel), nil
	}
	return "", fmt.Errorf("could not verify mount for %q", name)
}
