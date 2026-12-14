//go:build linux || darwin

package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// OpenTransfers opens a terminal client of the selected daemon. Neither closing
// the tray nor closing that terminal owns the daemon or a session's lifetime.
func (n *Native) OpenTransfers(ctx context.Context, state string, newSession bool) error {
	args, err := transferArguments(n.Binary, state, newSession)
	if err != nil {
		return err
	}
	return n.openTerminal(ctx, args)
}

// OpenSession links an Activity row to the same session, including offers.
func (n *Native) OpenSession(ctx context.Context, state, id string) error {
	args, err := transferArguments(n.Binary, state, false)
	if err != nil {
		return err
	}
	return n.openTerminal(ctx, append(args, "--session", id))
}

func (n *Native) OpenDownloads(ctx context.Context, state, profile, job, device string) error {
	args, err := downloadArguments(n.Binary, state, profile, job, device)
	if err != nil {
		return err
	}
	return n.openTerminal(ctx, args)
}

func downloadArguments(binary, state, profile, job, device string) ([]string, error) {
	args, err := transferArguments(binary, state, false)
	if err != nil {
		return nil, err
	}
	args[1] = "downloads"
	if profile != "" {
		if !filepath.IsAbs(profile) || strings.ContainsAny(profile, "\x00\r\n") {
			return nil, fmt.Errorf("invalid profile")
		}
		args[2], args[3] = "--profile", profile
	}
	if job != "" {
		args = append(args, "--job", job)
		if device != "" {
			args = append(args, "--device", device)
		}
	} else if device != "" {
		args = append(args, "--peer-settings", device)
	}
	return args, nil
}

func (n *Native) openTerminal(ctx context.Context, args []string) error {
	command, err := transferTerminal(runtime.GOOS, args, exec.LookPath)
	if err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		// osascript returns once Terminal has opened the independent shell.
		_, err = n.Run.Run(ctx, command.path, command.args...)
		if err != nil {
			// CommandContext reports the killed osascript process while
			// macOS may still be waiting for Automation consent.
			if ctx.Err() == context.DeadlineExceeded {
				return fmt.Errorf("timed out opening Terminal. Check GoSync’s access to Terminal in System Settings → Privacy & Security → Automation, then try again (%w)", ctx.Err())
			}
			return fmt.Errorf("open GoSync in Terminal (allow GoSync to control Terminal if macOS asks): %w", err)
		}
		return nil
	}
	return startTransferTerminal(ctx, command, 750*time.Millisecond)
}

func transferArguments(binary, state string, newSession bool) ([]string, error) {
	if state == "" {
		return nil, fmt.Errorf("choose an existing GoSync configuration in Settings first")
	}
	for _, path := range []string{binary, state} {
		if !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00\r\n") {
			return nil, fmt.Errorf("Transfer Manager needs absolute executable and state paths without control characters")
		}
	}
	info, err := os.Stat(binary)
	if err != nil {
		return nil, fmt.Errorf("locate bundled GoSync CLI: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return nil, fmt.Errorf("bundled GoSync CLI is not executable: %s", binary)
	}
	args := []string{binary, "tui", "--state-dir", state}
	if newSession {
		args = append(args, "--new")
	}
	return args, nil
}

type terminalCommand struct {
	path string
	args []string
}

// No user value is interpolated into AppleScript. quoted form escapes every
// complete argv value for Terminal's shell, including spaces and apostrophes.
const transferAppleScript = `on run argv
  set commandLine to ""
  repeat with argument in argv
    set commandLine to commandLine & quoted form of (argument as text) & " "
  end repeat
  tell application "Terminal"
    activate
    do script commandLine
  end tell
end run`

func transferTerminal(goos string, args []string, lookup func(string) (string, error)) (terminalCommand, error) {
	if goos == "darwin" {
		path, err := lookup("osascript")
		if err != nil {
			return terminalCommand{}, fmt.Errorf("macOS Terminal integration is unavailable: %w", err)
		}
		return terminalCommand{path, append([]string{"-e", transferAppleScript}, args...)}, nil
	}
	if goos != "linux" {
		return terminalCommand{}, fmt.Errorf("Transfer Manager terminal integration is unsupported on %s", goos)
	}
	// These terminals accept an argument vector after their execute switch.
	// Do not use $TERMINAL or a shell command string from the environment.
	for _, terminal := range []struct {
		name  string
		flags []string
	}{
		{"gnome-terminal", []string{"--"}},
		{"konsole", []string{"-e"}},
		{"xfce4-terminal", []string{"--execute"}},
		{"x-terminal-emulator", []string{"-e"}},
		{"xterm", []string{"-e"}},
	} {
		if path, err := lookup(terminal.name); err == nil {
			return terminalCommand{path, append(append([]string{}, terminal.flags...), args...)}, nil
		}
	}
	return terminalCommand{}, fmt.Errorf("no supported terminal was found; install GNOME Terminal, Konsole, Xfce Terminal or xterm, or run gosync --mode=terminal directly")
}

func startTransferTerminal(ctx context.Context, command terminalCommand, grace time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Do not use CommandContext: the tray action expires, but the new terminal
	// must remain open independently. All children are reaped without blocking UI.
	cmd := exec.Command(command.path, command.args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open Transfer Manager terminal: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("terminal could not open; launch GoSync from your desktop session or run gosync tui directly: %w", err)
		}
		return nil
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
