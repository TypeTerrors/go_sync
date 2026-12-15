package peerprofile

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// Unlike a profile's startup lock, this belongs to the actual host process.
// It spans listeners, discovery, service promotion and the final checkpoint.
// A terminal, tray, status command or setup preview never acquires it.
var ErrHostRunning = errors.New("a GoSync peer is already running on this computer. Open that peer or stop it before switching profiles")

func HoldHost() (*os.File, error) {
	// The previous terminal's lease has a short grace period for reconnects.
	// Allow a normal handoff to drain, without waiting on a persistent peer.
	until := time.Now().Add(2 * time.Second)
	for {
		f, err := tryHost(hostName)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, ErrHostRunning) {
			return nil, fmt.Errorf("reserve this computer for GoSync: %w", err)
		}
		if !time.Now().Before(until) {
			return nil, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}
