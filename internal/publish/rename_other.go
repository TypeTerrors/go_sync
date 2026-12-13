//go:build !darwin && !linux && !windows

package publish

import (
	"errors"
	"os"
)

func rename(from *os.File, src string, to *os.File, dst string) error {
	return errors.New("publication without replacement requires Linux, macOS or Windows")
}
