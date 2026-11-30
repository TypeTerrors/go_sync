//go:build desktop && (linux || darwin)

package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	desktopconfig "github.com/TypeTerrors/go_sync/internal/desktop/config"
)

func (a *App) changeReceiveFolder(ctx context.Context, folder string) error {
	if err := a.canChangeFolder(ctx); err != nil {
		return err
	}
	path, _ := a.selection()
	if path == "" {
		return fmt.Errorf("choose a synchronization configuration first")
	}
	info, err := os.Stat(folder)
	if err != nil {
		return err
	}
	if !info.IsDir() || !filepath.IsAbs(folder) {
		return fmt.Errorf("choose an existing local incoming folder")
	}
	root, err := a.validateReceiveFolder(ctx, folder)
	if err != nil {
		return err
	}
	if err = desktopconfig.SetReceiveFolder(path, root); err != nil {
		return err
	}
	// Reload only configuration. The chosen path never starts or replaces a job.
	return a.load(ctx, path)
}

func (a *App) openReceiveFolder(ctx context.Context) error {
	_, cfg := a.selection()
	if cfg.ReceiveFolder == "" {
		return fmt.Errorf("the selected configuration does not report an incoming folder; update its GoSync daemon")
	}
	if info, err := os.Stat(cfg.ReceiveFolder); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("incoming folder is not a directory")
		}
		return a.native.Open(ctx, cfg.ReceiveFolder)
	} else if !os.IsNotExist(err) {
		return err
	}
	root, err := a.validateReceiveFolder(ctx, cfg.ReceiveFolder)
	if err != nil {
		return err
	}
	// The inbox is normally created on first receipt. An explicit Open action
	// also creates the empty directory so Finder/the file manager can display it.
	if err = os.MkdirAll(root, 0755); err != nil {
		return err
	}
	return a.native.Open(ctx, root)
}

func (a *App) validateReceiveFolder(ctx context.Context, folder string) (string, error) {
	root, err := canonicalIncomingDirectory(folder)
	if err != nil {
		return "", err
	}
	private, err := canonicalIncomingDirectory(a.store.Dir)
	if err != nil {
		return "", err
	}
	if foldersOverlap(root, private) {
		return "", fmt.Errorf("incoming folder overlaps private GoSync configuration")
	}
	profiles, err := a.store.Profiles()
	if err != nil {
		return "", err
	}
	selected, _ := a.selection()
	if selected != "" {
		profiles = append(profiles, selected)
	}
	seen := map[string]bool{}
	for _, profile := range profiles {
		if seen[profile] {
			continue
		}
		seen[profile] = true
		cfg, err := a.client.Resolve(ctx, profile)
		if err != nil {
			return "", fmt.Errorf("cannot verify existing configuration before changing incoming folder: %w", err)
		}
		for _, reserved := range []string{cfg.Folder, cfg.StateDir} {
			canonical, err := canonicalIncomingDirectory(reserved)
			if err != nil {
				return "", err
			}
			if foldersOverlap(root, canonical) {
				return "", fmt.Errorf("incoming folder must be separate from every permanent synchronization folder and private history directory")
			}
		}
		config, err := filepath.EvalSymlinks(cfg.ConfigPath)
		if err != nil {
			return "", err
		}
		if foldersOverlap(root, config) {
			return "", fmt.Errorf("incoming folder must not contain a GoSync configuration file")
		}
	}
	return root, nil
}

// Resolve existing ancestors before making any directory or changing config.
// This also works before an inbox/state directory has first been created.
func canonicalIncomingDirectory(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("incoming and reserved folders need absolute local paths")
	}
	ancestor := filepath.Clean(path)
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(ancestor)
		if err == nil {
			info, err := os.Stat(resolved)
			if err != nil {
				return "", err
			}
			if !info.IsDir() {
				return "", fmt.Errorf("a selected folder path contains a non-directory")
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return "", err
		}
		suffix = append(suffix, filepath.Base(ancestor))
		ancestor = parent
	}
}
