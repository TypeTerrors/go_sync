//go:build linux || darwin

package peerprofile

import (
	"crypto/rand"
	"errors"
	"os"
	"runtime"
	"testing"
)

func TestExclusiveHostLock(t *testing.T) {
	// Never touch the machine's real GoSync slot during unit tests.
	name := "gosync.test." + rand.Text()
	if runtime.GOOS == "darwin" {
		t.Cleanup(func() { os.Remove("/private/tmp/" + name + ".lock") })
	}
	first, err := tryHost(name)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if second, err := tryHost(name); !errors.Is(err, ErrHostRunning) {
		if second != nil {
			second.Close()
		}
		t.Fatalf("second host was not refused: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := tryHost(name)
	if err != nil {
		t.Fatalf("slot was not released: %v", err)
	}
	next.Close()
}
