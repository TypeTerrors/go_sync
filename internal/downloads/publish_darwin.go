package downloads

import "golang.org/x/sys/unix"

func publish(from int, src string, to int, dst string) error {
	return unix.RenameatxNp(from, src, to, dst, unix.RENAME_EXCL)
}
