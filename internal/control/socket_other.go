//go:build !linux && !darwin

package control

import (
	"fmt"
	"net"
	"path/filepath"
)

func Supported() bool                    { return false }
func SocketPath(state string) string     { return filepath.Join(state, "control.sock") }
func endpointOwned(string) (bool, error) { return false, nil }

type Endpoint struct{ net.Listener }

func Listen(string) (*Endpoint, error) {
	return nil, fmt.Errorf("local transfer-session controls currently require macOS or Linux")
}

func checkPeerUser(net.Conn) error {
	return fmt.Errorf("local control is unsupported on this platform")
}
