//go:build desktop && linux

package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/systray"
)

// The Linux tray uses D-Bus and only opens GTK windows on demand. A detached
// peer or lingering user manager can keep D-Bus alive across graphical logouts.
// Bind the tray lock to the original local display, never to a panel process
// (which can restart during a session) or to the background peer.
func localDisplay() string {
	if name := os.Getenv("WAYLAND_DISPLAY"); name != "" {
		if filepath.IsAbs(name) {
			return name
		}
		if dir := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(dir) && filepath.Base(name) == name {
			return filepath.Join(dir, name)
		}
		return ""
	}
	if os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		// Xwayland can start and stop independently of the compositor.
		if dir := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(dir) {
			return filepath.Join(dir, "wayland-0")
		}
		return ""
	}
	name, local := strings.CutPrefix(os.Getenv("DISPLAY"), ":")
	if !local {
		return ""
	}
	number, _, _ := strings.Cut(name, ".")
	if _, err := strconv.ParseUint(number, 10, 32); err != nil {
		return ""
	}
	return filepath.Join("/tmp/.X11-unix", "X"+number)
}

func displayEnded(socket string) func() bool {
	first, err := os.Stat(socket)
	if err != nil || first.Mode()&os.ModeSocket == 0 {
		return nil
	}
	return func() bool {
		current, err := os.Stat(socket)
		return os.IsNotExist(err) || err == nil && !os.SameFile(first, current)
	}
}

func (a *App) watchDisplay() {
	ended := displayEnded(localDisplay())
	if ended == nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.session.Context.Done():
			return
		case <-ticker.C:
			if ended() {
				a.session.Close()
				systray.Quit()
				return
			}
		}
	}
}
