//go:build desktop && (linux || darwin)

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/TypeTerrors/go_sync/internal/desktop/ui"
	"github.com/TypeTerrors/go_sync/internal/version"
)

func main() {
	if err := run(); err != nil {
		if len(os.Args) > 1 {
			fmt.Fprintln(os.Stderr, err)
		} else {
			ui.ReportStartupError(err)
		}
		os.Exit(1)
	}
}
func run() error {
	return runArgs(os.Args[1:], os.Stdout)
}
func runArgs(args []string, output io.Writer) error {
	// Version inspection must work without a display, companion daemon, login
	// home, or existing profile. In particular it must never open a setup dialog.
	if len(args) == 1 && args[0] == "--version" {
		_, err := fmt.Fprintln(output, "GoSync Desktop "+version.Summary())
		return err
	}
	startMode := len(args) == 1 && (args[0] == "--login" || args[0] == "--setup")
	if len(args) > 0 && !startMode && (len(args) != 2 || (args[0] != "--profile" && args[0] != "--config" && args[0] != "--state-dir") || !filepath.IsAbs(args[1])) {
		return fmt.Errorf("choose --version, --login, --setup or a single absolute --profile, --config or --state-dir")
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	binary := filepath.Join(filepath.Dir(executable), "gosync")
	if info, err := os.Stat(binary); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("companion gosync daemon is missing beside the desktop executable; reinstall the desktop package")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if err = os.Chdir(home); err != nil {
		return err
	}
	return ui.Run(binary, executable, args...)
}
