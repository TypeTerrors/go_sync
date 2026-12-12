//go:build !darwin && !linux

package downloads

import "errors"

func publish(from int, src string, to int, dst string) error {
	return errors.New("downloads require macOS or Linux")
}
