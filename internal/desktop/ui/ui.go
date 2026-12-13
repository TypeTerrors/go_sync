//go:build desktop && (linux || darwin)

// Package ui is the native tray adapter. All I/O and dialogs run away from the
// native main loop; menu mutations use systray's goroutine-safe API.
package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/systray"
	"github.com/TypeTerrors/go_sync/assets/icons"
	"github.com/TypeTerrors/go_sync/internal/configfile"
	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/desktop/config"
	"github.com/TypeTerrors/go_sync/internal/desktop/controller"
	"github.com/TypeTerrors/go_sync/internal/desktop/platform"
	"github.com/TypeTerrors/go_sync/internal/desktop/status"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/ncruces/zenity"
)

type App struct {
	initial                                                []string
	store                                                  config.Store
	client                                                 config.Client
	native                                                 *platform.Native
	control                                                *controller.Controller
	session                                                *controller.Session
	mu                                                     sync.RWMutex
	path                                                   string
	cfg                                                    configfile.Description
	problem                                                string
	model                                                  status.Model
	service                                                status.Service
	busy                                                   atomic.Bool
	starting                                               atomic.Bool
	presentation                                           presentationState
	actions                                                chan string
	health, folder, peers, files, transfers, receive, send *systray.MenuItem
	start, stop, rescan, login, trayLogin                  *systray.MenuItem
}

func Run(binary, executable string, initial ...string) error {
	store, err := config.DefaultStore()
	if err != nil {
		return err
	}
	lock, err := platform.LockTray(filepath.Join(store.Dir, "desktop.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	if !zenity.IsAvailable() {
		return fmt.Errorf("native dialogs are unavailable; on Ubuntu install zenity and launch from your desktop session")
	}
	native, err := platform.New(binary, executable)
	if err != nil {
		return err
	}
	a := &App{initial: initial, store: store, client: config.Client{Binary: binary, Run: platform.Exec{}}, native: native, session: controller.NewSession(), actions: make(chan string, 16)}
	a.control = &controller.Controller{Service: native, Daemon: a.client, Read: status.Read, Busy: platform.StateBusy}
	defer a.session.Close()
	return a.runPresentation()
}
func (a *App) options(title string) []zenity.Option {
	return []zenity.Option{zenity.Title("GoSync · " + title), zenity.Context(a.session.Context)}
}
func (a *App) question(title, text string) error {
	if handled, err := a.nativeQuestion(title, text); handled {
		return err
	}
	return zenity.Question(text, append(a.options(title), zenity.DefaultCancel())...)
}
func commandContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 2*time.Minute)
}

func (a *App) action(fn func(context.Context) error) {
	a.dialogAction(func(ctx context.Context) error {
		ctx, cancel := commandContext(ctx)
		defer cancel()
		return fn(ctx)
	})
}

// A user may spend minutes in a folder picker. Keep the busy guard and tray
// cancellation active throughout, and bound each peer call separately.
func (a *App) dialogAction(fn func(context.Context) error) {
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.busy.Store(false)
		if err := fn(a.session.Context); err != nil && !errors.Is(err, zenity.ErrCanceled) && a.session.Context.Err() == nil {
			_ = a.showMessage("Could not complete action", err.Error(), true)
		}
	}()
}
func (a *App) ready() {
	systray.SetTemplateIcon(icons.Template("unavailable"), icons.Color("unavailable"))
	systray.SetTooltip("GoSync Desktop")
	systray.SetTitle("GoSync")
	a.preparePresentation()
	a.health = systray.AddMenuItem("GoSync · Loading…", "")
	a.health.Disable()
	a.folder = systray.AddMenuItem("Folder: not configured", "")
	a.folder.Disable()
	a.peers = systray.AddMenuItem("Peers: —", "")
	a.peers.Disable()
	a.files = systray.AddMenuItem("Tracked entries: —", "")
	a.files.Disable()
	a.transfers = systray.AddMenuItem("Transfers: —", "")
	a.transfers.Disable()
	a.receive = systray.AddMenuItem("↓ Receiving: —", "")
	a.receive.Disable()
	a.send = systray.AddMenuItem("↑ Sending: —", "")
	a.send.Disable()
	systray.AddSeparator()
	search := systray.AddMenuItem("Search & Download…", "Search and inspect downloads in your terminal")
	details := systray.AddMenuItem("Activity…", "Downloads, folder transfers and peers")
	downloadsFolder := systray.AddMenuItem("Open Downloads Folder", "")
	syncMenu := systray.AddMenuItem("Folder Sync", "Permanent synchronization controls")
	open := syncMenu.AddSubMenuItem("Open Sync Folder", "")
	a.rescan = syncMenu.AddSubMenuItem("Rescan Now", "")
	pauseSync := syncMenu.AddSubMenuItem("Pause or Resume Sync", "Leave downloads and folder transfers running")
	transferManager := systray.AddMenuItem("Transfer Manager…", "Open the terminal menu for temporary folder transfers")
	newTransfer := systray.AddMenuItem("Send a Folder…", "Choose a source folder and receiving computers")
	systray.AddSeparator()
	a.start = systray.AddMenuItem("Start GoSync", "")
	a.stop = systray.AddMenuItem("Stop GoSync", "Stop this peer and its jobs. Pause Sync only pauses the permanent folder.")
	settings := systray.AddMenuItem("Settings…", "")
	logs := systray.AddMenuItem("View Logs…", "")
	systray.AddSeparator()
	a.login, a.trayLogin = loginItems(a.native.TrayLogin())
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit Tray · keep peer running", "")
	a.finishPresentation()
	go a.poll()
	go func() {
		for {
			select {
			case <-a.session.Context.Done():
				return
			case <-quit.ClickedCh:
				a.session.Close()
				systray.Quit()
				return
			case <-search.ClickedCh:
				a.dispatch("search")
			case <-downloadsFolder.ClickedCh:
				a.dispatch("downloads-folder")
			case <-pauseSync.ClickedCh:
				a.dispatch("toggle-sync")
			case <-open.ClickedCh:
				a.dispatch("open")
			case <-a.rescan.ClickedCh:
				a.dispatch("rescan")
			case <-a.start.ClickedCh:
				a.dispatch("start")
			case <-a.stop.ClickedCh:
				a.dispatch("stop")
			case <-details.ClickedCh:
				a.dispatch("details")
			case <-transferManager.ClickedCh:
				a.dispatch("transfer-manager")
			case <-newTransfer.ClickedCh:
				a.dispatch("new-transfer")
			case <-logs.ClickedCh:
				a.dispatch("logs")
			case <-settings.ClickedCh:
				a.dispatch("settings")
			case <-a.login.ClickedCh:
				a.dispatch("login")
			case <-a.trayLogin.ClickedCh:
				a.dispatch("tray-login")
			case action := <-a.actions:
				a.dispatch(action)
			}
		}
	}()
	a.dialogAction(func(ctx context.Context) error {
		err := a.selectInitialPeer(ctx)
		if err != nil && !errors.Is(err, zenity.ErrCanceled) {
			a.setProblem(err)
		}
		return err
	})
}
func (a *App) selection() (string, configfile.Description) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.path, a.cfg
}
func (a *App) setProblem(err error) { a.mu.Lock(); defer a.mu.Unlock(); a.problem = err.Error() }
func (a *App) load(ctx context.Context, path string) error {
	ctx, cancel := commandContext(ctx)
	defer cancel()
	cfg, err := a.client.Resolve(ctx, path)
	if err != nil {
		return err
	}
	return a.rememberConfig(path, cfg)
}

func (a *App) rememberConfig(path string, cfg configfile.Description) error {
	if err := a.store.Select(path); err != nil {
		return err
	}
	if err := peerprofile.Save(a.store.Dir, peerprofile.Selection{Config: path}); err != nil {
		return err
	}
	a.mu.Lock()
	a.path, a.cfg, a.problem = path, cfg, ""
	a.mu.Unlock()
	return nil
}

const disclosure = "Automatic LAN mode is unencrypted and unauthenticated. Other GoSync peers in the same LAN group can read, modify, and delete files in this folder. With automatic receiving enabled, reachable GoSync peers can also deliver transfers into your incoming folder without per-transfer approval. Use only on a trusted network.\n\nExisting files will be published to peers; remote changes and deletions can arrive here. Concurrent edits may create conflicts. Keep a separate backup."

func (a *App) startService(ctx context.Context, path string) error {
	a.starting.Store(true)
	defer a.starting.Store(false)
	deadline, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	return a.control.Start(deadline, path)
}
func (a *App) startSync(ctx context.Context) error {
	path, cfg := a.selection()
	if path == "" {
		return a.selectInitialPeer(ctx)
	}
	if cfg.Profile != "" {
		return a.attachPeer(ctx, cfg.Profile, true)
	}
	if cfg.ConfigPath == "" {
		return fmt.Errorf("start this peer through its owning service")
	}
	if err := a.load(ctx, path); err != nil {
		return err
	}
	_, cfg = a.selection()
	if cfg.Insecure {
		if err := a.question("Start automatic LAN sync?", disclosure); err != nil {
			return err
		}
	}
	return a.startService(ctx, path)
}
func (a *App) poll() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var meter status.Meter
	previousPath := ""
	previousHealth := status.Health("")
	for {
		path, cfg := a.selection()
		if path != previousPath {
			meter.Reset()
			previousPath = path
		}
		ctx, cancel := context.WithTimeout(a.session.Context, 3*time.Second)
		peer, peerErr := a.readPeer(ctx, cfg)
		service, serviceErr := a.inspect(ctx, cfg)
		cancel()
		s, readErr := status.Read(cfg.StateDir)
		if cfg.StateDir == "" {
			readErr = fmt.Errorf("choose a synchronization folder in Settings")
		}
		if serviceErr != nil {
			service.Detail = serviceErr.Error()
			service.State = status.Unknown
		}
		now := time.Now()
		if a.starting.Load() && !status.Fresh(s, now) {
			service.State = status.Starting
		}
		model := status.Classify(service, s, readErr, now, cfg.SyncInterval, meter.Observe(s, now))
		if peerErr == nil {
			model = model.WithPeer(peer, now)
			if cfg.Profile != "" {
				applyTransferSettings(&cfg, peer)
			}
		} else if cfg.Profile != "" && !errors.Is(peerErr, control.ErrUnavailable) {
			model.Health, model.Title, model.Detail = status.Unavailable, "Peer unavailable", peerErr.Error()
		}
		if path == "" {
			model.Health, model.Title = status.Unavailable, "Choose a folder in Settings"
		}
		a.mu.Lock()
		if a.path != path {
			a.mu.Unlock()
			continue
		}
		if cfg.Profile != "" && peerErr == nil {
			a.cfg.ReceiveMode, a.cfg.ReceiveFolder = cfg.ReceiveMode, cfg.ReceiveFolder
		}
		if a.problem != "" {
			model.Health, model.Title, model.Detail = status.Error, "Configuration error", a.problem
		}
		a.model, a.service = model, service
		a.mu.Unlock()
		if a.session.Context.Err() != nil {
			return
		}
		a.health.SetTitle("GoSync · " + model.Title)
		if model.Peer != nil {
			a.folder.SetTitle("This device · " + model.Peer.Downloads.Device.Name)
		} else if cfg.Folder != "" {
			a.folder.SetTitle("Folder: " + filepath.Base(cfg.Folder))
		} else {
			a.folder.SetTitle("This device · offline")
		}
		a.peers.SetTitle(fmt.Sprintf("Peers: %d recently reachable / %d known", model.Peers, model.KnownPeers))
		files := "—"
		if model.Fresh {
			files = fmt.Sprint(model.Files)
		}
		if model.Peer != nil {
			a.files.SetTitle(fmt.Sprintf("%d downloading · %d mirroring · %d need attention", model.Peer.Downloads.Active, model.Peer.Downloads.Mirroring, model.Peer.Downloads.Attention+model.Peer.PendingTransfers))
		} else {
			a.files.SetTitle("Tracked entries: " + files)
		}
		a.transfers.SetTitle(fmt.Sprintf("Transfers: %d active", model.Transfers))
		down, up := "—", "—"
		if model.Rates.Valid {
			down, up = rate(model.Rates.Receive), rate(model.Rates.Send)
		}
		a.receive.SetTitle("↓ Receiving: " + down)
		a.send.SetTitle("↑ Sending: " + up)
		if model.Health != previousHealth {
			systray.SetTemplateIcon(icons.Template(string(model.Health)), icons.Color(string(model.Health)))
			previousHealth = model.Health
		}
		if service.Enabled {
			a.login.Check()
		} else {
			a.login.Uncheck()
		}
		if a.native.TrayLogin() {
			a.trayLogin.Check()
		} else {
			a.trayLogin.Uncheck()
		}
		available := !a.busy.Load()
		setEnabled(a.start, available && service.State != status.Running && service.State != status.Starting && !model.Fresh)
		setEnabled(a.stop, available && canStop(model, service))
		setEnabled(a.rescan, available && canRescan(model, cfg))
		a.present(path, model, cfg, service, now)
		select {
		case <-a.session.Context.Done():
			return
		case <-ticker.C:
		}
	}
}
func setEnabled(item *systray.MenuItem, enabled bool) {
	if enabled {
		item.Enable()
	} else {
		item.Disable()
	}
}
func rate(n float64) string {
	if n >= 1e6 {
		return fmt.Sprintf("%.1f MB/s", n/1e6)
	}
	if n >= 1e3 {
		return fmt.Sprintf("%.1f kB/s", n/1e3)
	}
	return fmt.Sprintf("%.0f B/s", n)
}

// ReportStartupError is graphical even when launched without a terminal.
func ReportStartupError(err error) {
	_ = zenity.Error(err.Error(), zenity.Title("GoSync Desktop"))
	fmt.Fprintln(os.Stderr, err)
}

// dispatch is shared by native menus and the Linux dashboard.
func (a *App) dispatch(action string) {
	if a.handleWindowAction(action) {
		return
	}
	switch action {
	case "search", "downloads-folder", "toggle-sync":
		a.action(func(ctx context.Context) error { return a.peerAction(ctx, action, "", "") })
	case "transfer-manager", "new-transfer":
		a.action(func(ctx context.Context) error {
			_, cfg := a.selection()
			return a.native.OpenTransfers(ctx, cfg.StateDir, action == "new-transfer")
		})
	case "quit":
		a.session.Close()
		systray.Quit()
	case "open":
		a.action(func(ctx context.Context) error {
			_, cfg := a.selection()
			if cfg.Folder == "" {
				return fmt.Errorf("choose a folder in Settings first")
			}
			return a.native.Open(ctx, cfg.Folder)
		})
	case "rescan":
		a.action(func(ctx context.Context) error {
			p, _ := a.selection()
			if err := a.control.Rescan(ctx, p); err != nil {
				return err
			}
			return a.showMessage("Rescan", "Local rescan completed. Peer reconciliation continues in the background.", false)
		})
	case "start":
		a.dialogAction(a.startSync)
	case "stop":
		a.action(a.stopPeer)
	case "details", "settings":
		if err := a.openWindow(action); err != nil {
			a.action(func(context.Context) error { return err })
		}
	case "logs":
		a.action(a.viewPeerLogs)
	case "login":
		a.action(a.toggleLogin)
	case "tray-login":
		a.action(func(ctx context.Context) error { return a.native.SetTrayLogin(ctx, !a.native.TrayLogin()) })
	}
}
