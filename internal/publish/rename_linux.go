package publish

import (
	"os"

	"golang.org/x/sys/unix"
)

func rename(from *os.File, src string, to *os.File, dst string) error {
	return unix.Renameat2(int(from.Fd()), src, int(to.Fd()), dst, unix.RENAME_NOREPLACE)
}
