package main

import (
	"fmt"

	"github.com/TypeTerrors/go_sync/internal/configfile"
	"github.com/TypeTerrors/go_sync/internal/pathguard"
)

const lanFolderID = "gosync-lan"

func defaultConfigPath() (string, error)          { return configfile.DefaultPath() }
func startupArgs(args []string) ([]string, error) { return configfile.StartupArgs(args) }

func outsideFolder(folder, name string) error {
	inside, err := pathguard.Within(folder, name)
	if err != nil {
		return err
	}
	if inside {
		return fmt.Errorf("%s must be outside the synchronized folder %s", name, folder)
	}
	return nil
}
