//go:build !darwin && !linux

package main

import (
	"context"
	"github.com/TypeTerrors/go_sync/internal/control"
)

func (downloadOptions) startManaged(context.Context, *control.Client, bool) (bool, error) {
	return false, control.ErrUnavailable
}
func (downloadOptions) stopManaged(context.Context, peerStatus) error { return control.ErrUnavailable }
