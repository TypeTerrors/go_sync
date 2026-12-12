package downloads

import (
	"os"
	"syscall"
)

func changed(info os.FileInfo) int64 { return info.Sys().(*syscall.Stat_t).Ctimespec.Nano() }
