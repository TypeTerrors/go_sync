//go:build !linux && !darwin

package peerprofile

import (
	"context"
	"errors"
	"os"
)

func Lock(context.Context, string) (*os.File, error) {
	return nil, errors.New("GoSync peers require macOS or Linux")
}
