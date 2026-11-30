//go:build darwin

package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/internal/control"
)

// TestLiveMacTransferTerminal is deliberately opt-in: it opens real Terminal
// windows and may need the user's ordinary macOS Automation consent. The Python
// harness supplies a test-owned daemon, never an installed service or profile.
func TestLiveMacTransferTerminal(t *testing.T) {
	if os.Getenv("GOSYNC_TEST_MAC_TERMINAL") != "1" {
		t.Skip("requires a logged-in Mac; run python3 integration/macos_terminal.py")
	}
	binary, state := os.Getenv("GOSYNC_MAC_TERMINAL_BINARY"), os.Getenv("GOSYNC_MAC_TERMINAL_STATE")
	if !filepath.IsAbs(binary) || !filepath.IsAbs(state) {
		t.Fatal("the live harness must supply absolute test binary and state paths")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client := control.NewClient(control.SocketPath(state))
	defer client.Close()
	before, err := client.Snapshot(ctx)
	if err != nil || before.PID <= 0 {
		t.Fatal("test daemon unavailable", err)
	}
	native, err := New(binary, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, fresh := range []bool{false, true} {
		t.Run(fmt.Sprintf("new=%t", fresh), func(t *testing.T) {
			args, err := transferArguments(binary, state, fresh)
			if err != nil {
				t.Fatal(err)
			}
			// Capture IDs before opening anything, so cleanup cannot close a
			// window that belonged to the user before this test.
			existing, err := macTerminalScript(ctx, macTerminalWindowIDs)
			if err != nil {
				t.Fatal("inspect Terminal permissions", err)
			}
			known := make(map[string]bool)
			for _, id := range strings.Split(existing, ",") {
				known[strings.TrimSpace(id)] = true
			}
			var owned *macTerminalProcess
			var windowID string
			t.Cleanup(func() {
				cleanupCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
				defer stop()
				if owned != nil {
					current, findErr := findMacTerminalProcess(args)
					if findErr != nil {
						t.Error("verify test UI ownership before cleanup", findErr)
						return
					}
					if current != nil && current.pid == owned.pid && current.tty == owned.tty {
						if err := syscall.Kill(owned.pid, syscall.SIGTERM); err != nil && err != syscall.ESRCH {
							t.Error("stop test-owned UI", err)
							return
						}
						for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
							current, _ = findMacTerminalProcess(args)
							if current == nil {
								break
							}
							time.Sleep(50 * time.Millisecond)
						}
						if current != nil {
							t.Error("test UI did not exit; leaving its Terminal window open")
							return
						}
					}
				}
				if windowID != "" && !known[windowID] {
					if _, err := macTerminalScript(cleanupCtx, macTerminalClose, windowID, owned.tty); err != nil {
						t.Error("close only the test-owned Terminal window", err)
					}
				}
			})
			if err := native.OpenTransfers(ctx, state, fresh); err != nil {
				t.Fatal("real macOS Terminal launcher", err)
			}
			for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
				owned, err = findMacTerminalProcess(args)
				if err != nil {
					t.Fatal(err)
				}
				if owned != nil {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			if owned == nil {
				t.Fatal("Terminal did not start the exact test-owned TUI command")
			}
			windowID, err = macTerminalScript(ctx, macTerminalFindWindow, owned.tty)
			if err != nil || windowID == "" || known[windowID] {
				t.Fatal("launcher did not create an identifiable separate test window", err)
			}
			want := "Temporary folder transfers"
			if fresh {
				want = "Choose a source folder"
			}
			var contents string
			for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
				contents, err = macTerminalScript(ctx, macTerminalContents, owned.tty)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(contents, want) && strings.Contains(contents, "Connected") {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			if !strings.Contains(contents, want) || !strings.Contains(contents, "Connected") {
				t.Logf("owned Terminal contents: %q", contents)
				t.Fatalf("the owned Terminal window never showed a connected %q screen", want)
			}
		})
	}
	after, err := client.Snapshot(ctx)
	if err != nil || after.PID != before.PID || after.Device.ID != before.Device.ID {
		t.Fatal("closing terminal UIs affected the daemon", err)
	}
}

type macTerminalProcess struct {
	pid int
	tty string
}

func findMacTerminalProcess(args []string) (*macTerminalProcess, error) {
	out, err := exec.Command("/bin/ps", "-axo", "pid=,uid=,tty=,command=").Output()
	if err != nil {
		return nil, err
	}
	var result *macTerminalProcess
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[1] != strconv.Itoa(os.Getuid()) || strings.Join(fields[3:], " ") != strings.Join(args, " ") {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 || fields[2] == "??" {
			return nil, fmt.Errorf("test UI has no usable Terminal identity")
		}
		if result != nil {
			return nil, fmt.Errorf("multiple matching test UI processes; refusing ambiguous cleanup")
		}
		result = &macTerminalProcess{pid: pid, tty: "/dev/" + fields[2]}
	}
	return result, nil
}

func macTerminalScript(ctx context.Context, script string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", append([]string{"-e", script}, args...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("Terminal automation: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

const macTerminalWindowIDs = `if application "Terminal" is running then
  tell application "Terminal" to return id of every window
end if`

const macTerminalFindWindow = `on run argv
  tell application "Terminal"
    repeat with w in windows
      repeat with t in tabs of w
        if tty of t is item 1 of argv then return (id of w) as text
      end repeat
    end repeat
  end tell
  error "test Terminal window was not found"
end run`

const macTerminalContents = `on run argv
  tell application "Terminal"
    repeat with w in windows
      repeat with t in tabs of w
        if tty of t is item 1 of argv then return contents of (contents of t)
      end repeat
    end repeat
  end tell
  error "test Terminal tab was not found"
end run`

const macTerminalClose = `on run argv
  tell application "Terminal"
    repeat with w in windows
      if (id of w) as text is item 1 of argv then
        if (count of tabs of w) is not 1 then error "test window acquired another tab; leaving it open"
        if tty of selected tab of w is not item 2 of argv then error "test window identity changed"
        if busy of selected tab of w then error "test terminal is still busy; leaving it open"
        close w saving no
        return
      end if
    end repeat
  end tell
end run`
