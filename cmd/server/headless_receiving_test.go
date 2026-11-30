package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/internal/configfile"
	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/telemetry"
)

func headlessReceivingCommand(t *testing.T, operation, config, mode, incoming string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestHeadlessReceivingHelper$")
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(key, "HOME") && !strings.EqualFold(key, "USERPROFILE") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env, "GOSYNC_HEADLESS_OPERATION="+operation, "GOSYNC_HEADLESS_CONFIG="+config, "GOSYNC_HEADLESS_MODE="+mode, "GOSYNC_HEADLESS_INCOMING="+incoming)
	return cmd
}

// Omit home only in a child process: other tests and the invoking desktop keep
// their own environment. Explicit deployments never needed a login home.
func TestHeadlessReceivingWithoutHome(t *testing.T) {
	for _, mode := range []string{"automatic", "manual", "off"} {
		for _, explicit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/explicit=%t", mode, explicit), func(t *testing.T) {
				dir := t.TempDir()
				config := filepath.Join(dir, "profile.json")
				incoming := ""
				if explicit {
					incoming = filepath.Join(dir, "Incoming")
				}
				run := func(operation string) []byte {
					t.Helper()
					cmd := headlessReceivingCommand(t, operation, config, mode, incoming)
					data, err := cmd.CombinedOutput()
					if err != nil {
						t.Fatalf("%s failed without a home: %v\n%s", operation, err, data)
					}
					return data
				}
				output := string(run("init"))
				if strings.Contains(output, "under  (") {
					t.Fatal("empty inbox advertised as ready", output)
				}
				if mode == "automatic" && !explicit && !strings.Contains(output, "Set receive-folder explicitly") {
					t.Fatal("missing actionable incoming-folder notice", output)
				}
				data := run("describe")
				var cfg configfile.Description
				if err := json.Unmarshal(data, &cfg); err != nil {
					t.Fatalf("description: %v\n%s", err, data)
				}
				if cfg.ReceiveMode != mode || cfg.ReceiveFolder != incoming {
					t.Fatalf("receiving settings changed: %+v", cfg)
				}
				if explicit {
					if _, err := os.Stat(incoming); !os.IsNotExist(err) {
						t.Fatal("configuration created an inbox", err)
					}
				}
			})
		}
	}
}

func TestHeadlessAutomaticInboxDoesNotStopPermanentDaemon(t *testing.T) {
	if !control.Supported() {
		t.Skip("native local session control requires macOS or Linux")
	}
	// Keep Unix socket paths short on macOS, where TempDir has a long prefix.
	dir, err := os.MkdirTemp("", "gs-nohome-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	// Resolve the existing parent before deriving a not-yet-created state path.
	// macOS's /var alias otherwise changes the fallback IPC socket hash at startup.
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	folder, state, config := filepath.Join(dir, "files"), filepath.Join(dir, "state"), filepath.Join(dir, "config.json")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	values := map[string]any{"sync-folder": folder, "state-dir": state, "folder-id": "headless-private-test", "insecure": true, "no-mdns": true, "port": port}
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, data, 0600); err != nil {
		t.Fatal(err)
	}
	logFile, err := os.Create(filepath.Join(dir, "daemon.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	cmd := headlessReceivingCommand(t, "daemon", config, "automatic", "")
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	exited := false
	defer func() {
		if !exited {
			_ = cmd.Process.Kill()
			<-done
		}
	}()
	client := control.NewClient(control.SocketPath(state))
	defer client.Close()
	wait := func(label string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case err := <-done:
				exited = true
				log, _ := os.ReadFile(logFile.Name())
				t.Fatalf("daemon exited during %s: %v\n%s", label, err, log)
			default:
			}
			if ready() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		log, _ := os.ReadFile(logFile.Name())
		t.Fatalf("timeout waiting for %s\n%s", label, log)
	}
	wait("running permanent job and unavailable automatic inbox", func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		snapshot, err := client.Snapshot(ctx)
		return err == nil && snapshot.PID == cmd.Process.Pid && snapshot.Permanent != nil && snapshot.Permanent.Running && snapshot.Receiving != nil && snapshot.Receiving.Mode == "automatic" && snapshot.Receiving.Folder == "" && snapshot.Receiving.Error != ""
	})
	content := []byte("permanent watcher works without a login home")
	if err := os.WriteFile(filepath.Join(folder, "observed.txt"), content, 0600); err != nil {
		t.Fatal(err)
	}
	wait("new file observed by the permanent watcher", func() bool {
		data, err := os.ReadFile(filepath.Join(state, "status.json"))
		var snapshot telemetry.StatusSnapshot
		return err == nil && json.Unmarshal(data, &snapshot) == nil && snapshot.PID == cmd.Process.Pid && snapshot.Running && snapshot.Files > 0
	})
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		exited = true
		if err != nil {
			t.Fatal("daemon did not shut down cleanly", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("daemon did not stop")
	}
	data, err = os.ReadFile(filepath.Join(state, "status.json"))
	var snapshot telemetry.StatusSnapshot
	if err != nil || json.Unmarshal(data, &snapshot) != nil || snapshot.Running {
		t.Fatal("clean stopped status missing", string(data), err)
	}
	log, _ := os.ReadFile(logFile.Name())
	if !strings.Contains(string(log), "set --receive-folder explicitly") {
		t.Fatal("missing actionable daemon notice", string(log))
	}
}

func TestHeadlessReceivingHelper(t *testing.T) {
	operation := os.Getenv("GOSYNC_HEADLESS_OPERATION")
	if operation == "" {
		return
	}
	config := os.Getenv("GOSYNC_HEADLESS_CONFIG")
	args := []string{"--config", config}
	var err error
	switch operation {
	case "init":
		args = append(args, "--sync-folder", filepath.Join(filepath.Dir(config), "Shared"), "--receive-mode", os.Getenv("GOSYNC_HEADLESS_MODE"))
		if incoming := os.Getenv("GOSYNC_HEADLESS_INCOMING"); incoming != "" {
			args = append(args, "--receive-folder", incoming)
		}
		err = initCommand(args)
	case "describe":
		err = runDaemon(args, true)
	case "daemon":
		err = runDaemon(args, false)
	default:
		t.Fatalf("unknown helper operation %q", operation)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}
