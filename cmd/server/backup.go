package main

import (
	"flag"
	"fmt"

	"github.com/TypeTerrors/go_sync/internal/servers"
)

func backupCommand(args []string) error {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	folder := flags.String("sync-folder", "", "Shared folder of a stopped replica")
	state := flags.String("state-dir", "", "Private state directory for that replica")
	out := flags.String("out", "", "New tar archive outside the workspace and state. Keep the printed SHA-256 separately")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *folder == "" || *state == "" || *out == "" || flags.NArg() != 0 {
		return fmt.Errorf("usage: gosync backup --sync-folder DIR --state-dir STATE --out NEW.tar")
	}
	e, err := servers.OpenStoredEngine(*folder, *state)
	if err != nil {
		return err
	}
	defer e.Close()
	digest, err := e.Backup(*out)
	if err != nil {
		return err
	}
	_, err = fmt.Println(digest)
	return err
}

func recoverCommand(args []string) error {
	flags := flag.NewFlagSet("recover", flag.ContinueOnError)
	archive := flags.String("archive", "", "Tar file created by gosync backup")
	digest := flags.String("sha256", "", "Trusted SHA-256 from the backup run")
	out := flags.String("out", "", "New recovery directory outside all synced folders")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *archive == "" || *digest == "" || *out == "" || flags.NArg() != 0 {
		return fmt.Errorf("usage: gosync recover --archive FILE.tar --sha256 DIGEST --out NEW-DIR")
	}
	return servers.Recover(*archive, *digest, *out)
}
