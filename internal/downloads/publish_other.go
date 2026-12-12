//go:build !darwin && !linux

package downloads

import "errors"

func publish(src, dst string) error {
	return errors.New("downloads require macOS or Linux")
}
