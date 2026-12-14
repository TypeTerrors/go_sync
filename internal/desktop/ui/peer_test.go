//go:build desktop && (linux || darwin)

package ui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/TypeTerrors/go_sync/internal/configfile"
	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/desktop/controller"
	"github.com/TypeTerrors/go_sync/internal/desktop/status"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	sm "github.com/TypeTerrors/go_sync/internal/sessionmodel"
)

type setupProbe struct {
	command string
	budget  time.Duration
}

func (r *setupProbe) Run(ctx context.Context, _ string, args ...string) (string, error) {
	r.command = args[0]
	if deadline, ok := ctx.Deadline(); ok {
		r.budget = time.Until(deadline)
	}
	path := args[len(args)-1]
	state := filepath.Join(path, "state")
	var response any = control.Activity{PID: 42, StateDir: state}
	if r.command == "config" {
		response = configfile.Description{ConfigPath: path, StateDir: state, Folder: filepath.Join(path, "docs")}
	}
	out, err := json.Marshal(response)
	return string(out), err
}

func TestSetupCommandsGetTheirOwnDeadlineAfterSelection(t *testing.T) {
	for _, tc := range []struct{ kind, command string }{
		{"--config", "config"}, {"--profile", "peer"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				path := t.TempDir()
				a := &App{session: controller.NewSession(), initial: []string{tc.kind, path}}
				defer a.session.Close()
				r := new(setupProbe)
				a.client.Run = r
				finished := make(chan error, 1)
				a.dialogAction(func(ctx context.Context) error {
					time.Sleep(3 * time.Minute) // user reviews the choice
					finished <- a.selectInitialPeer(ctx)
					return nil
				})
				if err := <-finished; err != nil {
					t.Fatal(err)
				}
				if selected, _ := a.selection(); selected != path {
					t.Fatalf("selected %q, want %q", selected, path)
				}
				if r.command != tc.command || r.budget != 2*time.Minute {
					t.Fatalf("after selection got command %q with %v left", r.command, r.budget)
				}
			})
		})
	}
}

func TestCanceledExplicitSetupDoesNotStartDefaultPeerOnRetry(t *testing.T) {
	a := &App{session: controller.NewSession(), initial: []string{"--setup"}}
	a.store.Dir = t.TempDir()
	r := new(setupProbe)
	a.client.Run = r
	// Abort the actual native picker before it can open, even on a headless
	// builder. Neither attempt should reach a host command.
	a.session.Close()
	if err := a.selectInitialPeer(a.session.Context); err == nil {
		t.Fatal("canceled setup selected a peer")
	}
	if err := a.startSync(a.session.Context); err == nil || r.command != "" {
		t.Fatalf("Start bypassed explicit setup after cancellation: %q, %v", r.command, err)
	}
}

func TestActivityYOLOPeerSettingsIdentity(t *testing.T) {
	now := time.Now()
	id := strings.Repeat("a", 32)
	a := control.Activity{PID: 4, Updated: now, LAN: "yolo", Downloads: dm.Activity{
		Peers: []dm.Peer{{Name: "Twin", ID: id, Online: true}, {Name: "Twin", ID: strings.Repeat("b", 32)}}}}
	model := (status.Model{}).WithPeer(a, now)
	check := func(want bool) {
		t.Helper()
		w := windowData("/studio", configfile.Description{}, model, status.Service{}, now)
		peers := w["peerRows"].([]map[string]string)
		if w["canManagePeer"] != want || (peers[0]["action"] == "peer-settings:"+id) != want || peers[1]["action"] != "" {
			t.Fatal("incorrect receiver control", peers)
		}
	}
	check(true)
	model.Fresh = false
	check(false)
	model.Fresh, model.Peer.LAN = true, "named"
	check(false)
	model.Peer.LAN, model.Peer.Insecure = "yolo", true
	check(false)
}

func TestActivityKeepsDuplicateNamesAndStableLinks(t *testing.T) {
	a, b := strings.Repeat("a", 32), strings.Repeat("c", 32)
	host := control.Activity{PID: 42, Updated: time.Now(), Downloads: dm.Activity{
		Peers: []dm.Peer{{Name: "Twin", ID: a}, {Name: "Twin", ID: b}},
		Jobs:  []dm.ActivityJob{{Name: "Coastline.bin", ID: a, State: dm.Offered}, {Name: "Coastline.bin", ID: b, State: dm.Complete}}}}
	model := (status.Model{}).WithPeer(host, time.Now())
	window := windowData("/studio", configfile.Description{}, model, status.Service{}, time.Now())
	peers := window["peerRows"].([]map[string]string)
	jobs := window["transferRows"].([]map[string]string)
	issues := window["issueRows"].([]map[string]string)
	if len(peers) != 2 || len(jobs) != 2 || len(issues) != 1 || peers[0]["id"] == peers[1]["id"] || jobs[0]["id"] == jobs[1]["id"] {
		t.Fatal(window)
	}
	if id, ok := downloadLink(issues[0]["action"]); !ok || id != a {
		t.Fatal(issues)
	}
	for _, s := range []string{"download:../../escape", "download:" + b + "/", "download:--argument", "download:" + strings.Repeat("g", 32)} {
		if _, ok := downloadLink(s); ok {
			t.Fatal(s)
		}
	}
}

func TestIncomingSettingsRemainIndependentOfDownloads(t *testing.T) {
	profile := t.TempDir()
	cfg := configfile.Description{Profile: profile}
	host := control.Activity{TransferMode: "manual", TransferFolder: "/sessions",
		Downloads: dm.Activity{Folder: "/downloads", Device: dm.Peer{Mode: "off"}}}
	applyTransferSettings(&cfg, host)
	data := windowData(profile, cfg, status.Model{Peer: &host}, status.Service{}, time.Now())
	if !strings.Contains(data["downloadStatus"].(string), "Incoming downloads off") {
		t.Fatal("receiving off should not imply local downloads are disabled", data["downloadStatus"])
	}
	if cfg.ReceiveMode != "manual" || cfg.ReceiveFolder != "/sessions" {
		t.Fatal(cfg)
	}
	for _, tc := range []struct{ options, folder, mode string }{
		{`{"folder":"/downloads","incoming-folder":"/incoming","receive-mode":"manual"}`, "/incoming", "manual"},
		{`{"folder":"/shared-default","local-only":"true"}`, "/shared-default", "off"},
		{`{"folder":"/shared-default"}`, "/shared-default", "automatic"},
	} {
		if err := os.WriteFile(filepath.Join(profile, "host-options.json"), []byte(tc.options), 0600); err != nil {
			t.Fatal(err)
		}
		a := &App{}
		if err := a.selectStoppedPeer(profile, cfg); err != nil {
			t.Fatal(err)
		}
		if a.cfg.ReceiveMode != tc.mode || a.cfg.ReceiveFolder != tc.folder {
			t.Fatal(a.cfg)
		}
	}
}

func TestTrayAtLoginObservesWithoutCreatingOrStartingAPeer(t *testing.T) {
	// A nil command runner also catches any attempt to run a host command.
	for _, setup := range []string{"fresh", "standalone", "ambiguous"} {
		t.Run(setup, func(t *testing.T) {
			a := &App{initial: []string{"--login"}}
			a.store.Dir = t.TempDir()
			profile := filepath.Join(a.store.Dir, "cascade")
			if setup != "fresh" {
				dir := filepath.Join(profile, "group", "identity")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "peer.pem"), []byte("test"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if setup == "ambiguous" {
				if err := os.WriteFile(filepath.Join(a.store.Dir, "default.yaml"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.selectInitialPeer(t.Context()); err != nil {
				t.Fatal(err)
			}
			path, cfg := a.selection()
			if setup == "standalone" {
				if path != profile || cfg.StateDir != filepath.Join(profile, "state") {
					t.Fatal("tray lost the selected socket", path, cfg)
				}
			} else if path != "" {
				t.Fatal("chose a profile without consent", path)
			}
			if len(a.initial) != 0 {
				t.Fatal("manual Start must still be available after login")
			}
			for _, name := range []string{"selected-peer.json", "cascade/state", "cascade/host-options.json"} {
				if _, err := os.Stat(filepath.Join(a.store.Dir, name)); !os.IsNotExist(err) {
					t.Fatal("unexpected login side effect", name, err)
				}
			}
		})
	}
}

func TestFolderOfferOpensExactSessionAndStopListsWork(t *testing.T) {
	id := strings.Repeat("b2", 16)
	p := control.Activity{Updated: time.Now(), PID: 12, Owner: "foreground", ActiveTransfers: 2,
		Transfers: []control.Transfer{{ID: id, State: "offered", Label: "Drafts", Role: "receive"}},
		Permanent: &sm.PermanentStatus{Configured: true},
		Downloads: dm.Activity{Active: 1, Mirroring: 3}}
	m := (status.Model{}).WithPeer(p, time.Now())
	cfg := configfile.Description{Folder: "/shared"}
	w := windowData("/config", cfg, m, status.Service{}, time.Now())
	for _, name := range []string{"issueRows", "transferRows"} {
		rows := w[name].([]map[string]string)
		if len(rows) != 1 {
			t.Fatal(rows)
		}
		if got, ok := transferLink(rows[0]["action"], "session:"); !ok || got != id {
			t.Fatal(rows)
		}
	}
	if canRescan(m, cfg) || canStop(m, status.Service{}) {
		t.Fatal("allowed control of paused sync or supervised process")
	}
	m.Peer.Permanent.Running = true
	if !canRescan(m, cfg) {
		t.Fatal("no rescan on running folder")
	}
	for _, part := range []string{"PID 12", "1 downloading", "3 mirroring", "2 active folder transfers", "Permanent", "Quit Tray"} {
		if !strings.Contains(stopWarning(p), part) {
			t.Fatalf("missing %q: %s", part, stopWarning(p))
		}
	}
	m.Peer.LocalOnly = true
	m.Peer.Insecure = true
	if data := (&App{}).dashboardData("/config", m, cfg, time.Now()); data["security"] != "Open LAN" {
		t.Fatal(data)
	}
}
