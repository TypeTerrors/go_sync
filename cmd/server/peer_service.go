//go:build darwin || linux

package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/desktop/platform"
	"github.com/TypeTerrors/go_sync/internal/desktop/status"
)

func (o downloadOptions) service() (*platform.Native, error) {
	if o.selection().Path() == "" {
		return nil, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	n, err := platform.New(exe, "")
	if err != nil {
		return nil, err
	}
	path, err := n.ManagedPath()
	if err != nil || path != o.selection().Path() {
		return nil, err
	}
	return n, nil
}

func (o downloadOptions) startManaged(ctx context.Context, c *control.Client, explicit bool) (bool, error) {
	service, err := o.service()
	if service == nil || err != nil {
		return false, err
	}
	if len(o.networkKey) > 0 {
		if err := o.checkSavedNetwork(); err != nil {
			return true, err
		}
	}
	if len(o.hostFlags) != 0 || o.link != nil {
		return true, errors.New("update the installed service settings before starting it")
	}
	state, err := service.Inspect(ctx)
	if err != nil {
		return true, err
	}
	if state.State != status.Starting && state.State != status.Running {
		if !explicit || state.State != status.Stopped {
			return true, errors.New("service is stopped or unavailable, check View Logs and use Start GoSync")
		}
		if o.config != "" {
			return true, errors.New("use Start GoSync in the tray to explicitly start permanent folder sync")
		}
		if err = service.Start(ctx); err != nil {
			return true, err
		}
	}
	for {
		s, err := o.probe(ctx, c)
		if err != nil {
			return true, err
		}
		if s.Running {
			return true, nil
		}
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (o downloadOptions) stopManaged(ctx context.Context, s peerStatus) error {
	service, err := o.service()
	if err != nil {
		return err
	}
	denied := errors.New("this peer is externally managed, stop it through its owning service")
	if service == nil {
		return denied
	}
	state, err := service.Inspect(ctx)
	if err != nil {
		return err
	}
	if state.ConfigPath != o.selection().Path() || s.PID <= 0 || state.PID != s.PID {
		return denied
	}
	return service.Stop(ctx)
}
