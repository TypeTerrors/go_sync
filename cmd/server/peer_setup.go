package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/downloads"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	"github.com/mattn/go-isatty"
)

func pickStartup(ctx context.Context, dir string) (peerprofile.Selection, error) {
	choices, err := peerprofile.Choices(dir)
	if err != nil {
		return peerprofile.Selection{}, err
	}
	switch len(choices) {
	case 0:
		return peerprofile.Selection{Profile: filepath.Join(dir, "cascade")}, nil
	case 1:
		return choices[0], nil
	}
	var labels []string
	for _, s := range choices {
		kind := "Folder Sync"
		if s.Profile != "" {
			kind = "Downloads"
		}
		labels = append(labels, kind+"  ·  "+s.Path())
	}
	index, err := cascade.ChooseProfile(ctx, labels)
	if err != nil {
		return peerprofile.Selection{}, err
	}
	s := choices[index]
	return s, peerprofile.Save(dir, s)
}

// Saving is separate from opening a profile. Until the user explicitly
// chooses to switch, even an applied draft leaves the current default alone.
func setupOptions(dir string, existing bool) cascade.SetupOptions {
	opts := cascade.SetupOptions{Existing: existing}
	if existing {
		opts.Profiles = func() ([]cascade.SavedProfile, error) { return savedDownloads(dir) }
	}
	opts.Apply = func(ctx context.Context, p cascade.SetupPlan) (cascade.SetupResult, error) {
		s, err := applySetup(ctx, dir, p, existing)
		if err == nil && existing && s.Profile != "" {
			info, inspectErr := describeDownload(dir, s.Profile)
			if inspectErr != nil {
				return s, inspectErr
			}
			info.Current = runningDownload(ctx, dir)
			s.Saved = &info
		}
		return s, err
	}
	return opts
}

func runSetup(ctx context.Context) error {
	if !isatty.IsTerminal(os.Stdin.Fd()) || !isatty.IsTerminal(os.Stdout.Fd()) {
		return errors.New("open gosync --setup in a terminal")
	}
	dir, err := peerprofile.Dir()
	if err != nil {
		return err
	}
	exists, err := hasProfile(dir)
	if err != nil {
		return err
	}
	s, service, err := cascade.Configure(ctx, setupOptions(dir, exists))
	if errors.Is(err, context.Canceled) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.Config != "" {
		return runDaemon(s.Args(), false)
	}
	o := downloadOptions{profile: downloadProfile(s.Profile), explicit: true, selecting: s.Saved, preferService: service}
	return o.execute(ctx)
}

func hasProfile(dir string) (bool, error) {
	choices, err := peerprofile.Choices(dir)
	if err != nil || len(choices) != 0 {
		return len(choices) > 0, err
	}
	// Source preferences alone do not configure a host. Never reuse a
	// partial profile or overwrite an existing host's settings.
	for _, file := range []string{"host-options.json", "state", "host.log", "group"} {
		if _, err := os.Lstat(filepath.Join(dir, "cascade", file)); err == nil {
			return true, nil
		} else if !os.IsNotExist(err) {
			return false, err
		}
	}
	return false, nil
}

func setupPath(path string) (string, error) {
	if strings.IndexFunc(path, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return "", errors.New("choose a printable path")
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = home + path[1:]
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("choose an absolute path or start with ~/")
	}
	return path, nil
}

func validateSetup(dir string, p cascade.SetupPlan) (folder, identity string, lan *lanSettings, err error) {
	folder, err = setupPath(p.Folder)
	if err != nil {
		return
	}
	if p.Trust == cascade.JoinGroup {
		identity, err = setupPath(p.Identity)
		if err != nil {
			return
		}
	}
	folder, err = downloads.SetupFolder(folder, p.Preset == cascade.FolderSync, dir, identity)
	if err != nil {
		return
	}
	lan, err = setupTrust(p, folder)
	return
}

func setupTrust(p cascade.SetupPlan, folder string) (*lanSettings, error) {
	// A stale credential must never turn a private draft into an open one.
	if p.Trust != cascade.NamedLAN && p.Trust != cascade.YOLO && p.Phrase != "" || p.Trust != cascade.JoinGroup && p.Identity != "" {
		return nil, errors.New("credentials do not match the selected group")
	}
	switch p.Preset {
	case cascade.Solo:
		if p.Trust != "" || p.Receive != "" {
			return nil, errors.New("Solo uses this computer only")
		}
	case cascade.Cascade:
		if p.Receive != "" && p.Receive != "automatic" && p.Receive != "manual" {
			return nil, errors.New("choose a receiving policy")
		}
		switch p.Trust {
		case cascade.OpenLAN:
			return &lanSettings{Mode: "open"}, nil
		case cascade.NamedLAN, cascade.YOLO:
			yolo := p.Trust == cascade.YOLO
			key, err := derivePasswordKey(p.Phrase, yolo)
			if err != nil {
				return nil, err
			}
			return &lanSettings{Mode: passwordMode(yolo), Key: key}, nil
		case cascade.CreateGroup, cascade.JoinGroup:
		default:
			return nil, errors.New("choose who can participate in Cascade")
		}
	case cascade.FolderSync:
		if p.Trust != cascade.CreateGroup && p.Trust != cascade.JoinGroup || p.Receive != "" {
			return nil, errors.New("choose a private Folder Sync group")
		}
		if len(p.FolderID) > 128 || p.FolderID == "" || strings.IndexFunc(p.FolderID, func(r rune) bool {
			return !(unicode.IsLetter(r) || unicode.IsNumber(r) || strings.ContainsRune("-_.", r))
		}) >= 0 {
			return nil, errors.New("use a short folder ID with letters, digits, dots, - or _")
		}
		if p.Trust == cascade.JoinGroup {
			entries, err := os.ReadDir(folder)
			if err != nil {
				return nil, err
			}
			if len(entries) != 0 {
				return nil, errors.New("join with an empty folder to keep existing files safe")
			}
		}
	default:
		return nil, errors.New("unknown preset")
	}
	return nil, nil
}

func applySetup(ctx context.Context, dir string, p cascade.SetupPlan, existing bool) (cascade.SetupResult, error) {
	var s cascade.SetupResult
	folder, identity, lan, err := validateSetup(dir, p)
	if err != nil {
		return s, err
	}
	if err = ctx.Err(); err != nil {
		return s, err
	}
	lock, err := peerprofile.Lock(ctx, dir)
	if err != nil {
		return s, err
	}
	defer lock.Close()
	// A bare launch uses the profile lock rather than the chooser lock.
	if !existing {
		launch, err := peerprofile.LockNew(ctx, filepath.Join(dir, "cascade"))
		if err != nil {
			return s, err
		}
		defer launch.Close()
		taken, err := hasProfile(dir)
		if err != nil {
			return s, err
		}
		if taken {
			return s, errors.New("another window finished setup, reopen to choose a peer")
		}
	}
	// Prepare new identities under an unpublished, private path. Failed
	// validation cannot leave a joinable half-profile in the default slot.
	root, err := os.MkdirTemp(dir, "profile-")
	if err != nil {
		return s, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(root)
		}
	}()
	draft := downloadProfile(root)
	if err = draft.initialize(identity, lan); err != nil {
		return s, fmt.Errorf("prepare identity: %w", err)
	}
	if p.Preset == cascade.FolderSync {
		s.Config = draft.path("peer.json")
		args := []string{"--config", s.Config, "--sync-folder", folder, "--state-dir", draft.path("state"), "--identity", draft.path("group", "identity"), "--folder-id", p.FolderID, "--receive-mode", "off"}
		// An empty join requires no bootstrap. The normal engine refuses a
		// folder populated after review instead of archiving user data.
		if p.Trust == cascade.CreateGroup {
			args = append(args, "--bootstrap", "seed")
		}
		if err = initWorkspace(args, io.Discard); err != nil {
			return s, err
		}
		if !existing {
			target := filepath.Join(dir, "default.json")
			if err = os.Link(s.Config, target); err != nil {
				return s, err
			}
			_ = os.Remove(s.Config)
			s.Config = target
		}
		if p.Trust == cascade.CreateGroup {
			s.Authority = draft.path("group", "authority")
		}
		keep = true
		return s, nil
	}
	options := map[string]string{"folder": folder}
	if p.Preset == cascade.Solo {
		options["local-only"] = "true"
	}
	if p.Receive != "" {
		options["receive-mode"] = p.Receive
	} else if p.Trust == cascade.YOLO {
		// Distinct from a service whose download mode is currently off:
		// other YOLO members must never be able to turn this sender on.
		options["send-only"] = "true"
	}
	if err = statefile.Write(draft.path("host-options.json"), options); err != nil {
		return s, err
	}
	if existing {
		keep = true
		s.Profile = root
		return s, nil
	}
	profile := downloadProfile(filepath.Join(dir, "cascade"))
	// Publish policy before identity so even a concurrent explicit launcher
	// cannot start a Solo profile with a sharing policy.
	if err = os.Link(draft.path("host-options.json"), profile.path("host-options.json")); err != nil {
		return s, err
	}
	if err = os.Rename(draft.path("group"), profile.path("group")); err != nil {
		_ = os.Remove(profile.path("host-options.json"))
		return s, err
	}
	s.Profile = string(profile)
	return s, nil
}
