//go:build darwin || linux

package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ManagedPath is a read-only check. A normal CLI launch must work without
// contacting systemd or launchd, even in a container without a session bus.
func (n *Native) ManagedPath() (string, error) {
	data, err := os.ReadFile(n.servicePath())
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !strings.Contains(string(data), managed) {
		return "", nil
	}
	return markedConfig(data), nil
}

func (n *Native) InstallPeer(ctx context.Context, profile string) error {
	if !filepath.IsAbs(profile) || strings.ContainsAny(profile, "\x00\r\n") {
		return fmt.Errorf("expected an absolute profile path")
	}
	if _, err := os.Stat(filepath.Join(profile, "group", "identity", "peer.pem")); err != nil {
		return err
	}
	if old, err := n.ManagedPath(); err != nil {
		return err
	} else if old != "" && old != profile {
		return fmt.Errorf("a different profile owns the login service: %s", old)
	}
	if b, err := os.ReadFile(n.servicePath()); err == nil && !strings.Contains(string(b), managed) {
		return fmt.Errorf("an existing service is already installed, keep its current configuration")
	}
	return n.install(ctx, profile, true)
}
