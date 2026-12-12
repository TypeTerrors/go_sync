package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/TypeTerrors/go_sync/internal/servers"
)

func pruneCommand(args []string) error {
	flags := flag.NewFlagSet("prune", flag.ContinueOnError)
	folder := flags.String("sync-folder", "", "Synchronized folder")
	state := flags.String("state-dir", "", "Existing state directory (service must be stopped)")
	age := flags.Duration("older-than", 30*24*time.Hour, "Age of history to retire")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *folder == "" || *state == "" || *age <= 0 || flags.NArg() != 0 {
		return fmt.Errorf("prune requires --sync-folder, --state-dir and a positive --older-than")
	}
	e, err := servers.OpenStoredEngine(*folder, *state)
	if err != nil {
		return err
	}
	defer e.Close()
	result, err := e.Prune(time.Now().Add(-*age))
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
