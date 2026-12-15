//go:build gosynclab

package peerprofile

import (
	"crypto/sha256"
	"fmt"
	"os"
)

// Multi-device test builds run a virtual computer per disposable home.
// The real host guard still applies between profiles on each computer.
// Production binaries have a constant name and no environment override.
var hostName = fmt.Sprintf("com.typeterrors.gosync.lab.%x", sha256.Sum256([]byte(os.Getenv("HOME"))))
