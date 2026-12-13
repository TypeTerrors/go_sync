//go:build !darwin && !linux

package autolan

import "errors"

func (l Link) bind(uintptr) error {
	return errors.New("LAN interface selection requires Linux or macOS")
}
