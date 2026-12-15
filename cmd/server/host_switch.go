package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
)

// Read a single same-user peer for the setup review. Ambiguous, managed
// or busy hosts never get a Stop & switch action. Merely visiting setup
// does not attach a terminal lease, start a service or change a default.
func runningDownload(ctx context.Context, dir string) cascade.RunningPeer {
	var current cascade.RunningPeer
	slots, err := runningSlots(dir)
	if err != nil || len(slots) > 1 {
		current.Problem = "Check the running GoSync services before switching."
		return current
	}
	if len(slots) == 0 {
		return current
	}
	path := slots[0]
	o := downloadOptions{profile: downloadProfile(path)}
	c := control.NewClient(control.SocketPath(o.stateDir()))
	defer c.Close()
	s, err := o.probe(ctx, c)
	profile, inspectErr := describeDownload(dir, path)
	if err != nil || inspectErr != nil || !s.Running || s.PID <= 0 || profile.ID != s.Downloads.Device.ID {
		current.Problem = "Cannot verify the running service. Reopen setup to refresh."
		return current
	}
	current = cascade.RunningPeer{Profile: path, ID: profile.ID, PID: s.PID, Terminals: s.Terminals,
		Temporary: s.Role == peerprofile.Interactive}
	switch {
	case s.Owner != "detached" || !current.Temporary && s.Role != peerprofile.Service:
		current.Problem = "Stop the externally managed peer before switching."
	case !s.CanSwitch && !current.Temporary:
		current.Problem = "Restart the service with this version before switching."
	case !current.Temporary && switchBusy(s.Activity):
		current.Problem = "Finish active transfers first, then reopen setup to switch."
	}
	return current
}

func switchBusy(s control.Activity) bool {
	return s.Busy() || s.PendingTransfers > 0
}

func checkSwitch(s control.Activity, req dm.Request) error {
	if s.Owner != "detached" || s.Role != peerprofile.Service || s.Terminals != 0 ||
		s.PID <= 0 || s.PID != req.ExpectedPID || req.ID == "" || s.Downloads.Device.ID != req.ID || switchBusy(s) {
		return errors.New("the reviewed service is no longer idle or has changed")
	}
	return nil
}

// Only a reviewed, still-idle detached service may be stopped. A temporary
// peer exits via the existing last-terminal lease, with its own work prompt.
func stopPrevious(ctx context.Context, picked cascade.SavedProfile) error {
	old := picked.Current
	if old.Profile == "" || old.Profile == picked.Profile || old.Temporary {
		return nil
	}
	dir := filepath.Dir(picked.Profile)
	stale := errors.New("the running peer changed or has active work, reopen setup to review it")
	if !picked.StopCurrent || old.Problem != "" || filepath.Dir(old.Profile) != dir || !downloadSlot(filepath.Base(old.Profile)) {
		return stale
	}
	lock, err := peerprofile.LockExisting(ctx, old.Profile)
	if err != nil {
		return err
	}
	defer lock.Close()
	// A just-closed embedded terminal may still be releasing its lease.
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		now := runningDownload(ctx, dir)
		if now.Problem != "" || now.Temporary || now.Profile != old.Profile || now.ID != old.ID || now.PID != old.PID {
			return stale
		}
		if now.Terminals == 0 {
			break
		}
		if now.Terminals > 1 || time.Now().After(deadline) {
			return errors.New("close the other GoSync terminal before switching")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	state := filepath.Join(old.Profile, "state")
	c := control.NewClient(control.SocketPath(state))
	defer c.Close()
	if _, err := c.Download(ctx, dm.Request{Action: "stop-for-switch", ID: old.ID, ExpectedPID: old.PID}); err != nil {
		return fmt.Errorf("could not stop the reviewed service: %w", err)
	}
	for {
		if active, err := control.StateInUse(state); err != nil || !active {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}
