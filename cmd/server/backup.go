package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"

	"filippo.io/age"
	"github.com/TypeTerrors/go_sync/internal/publish"
	"github.com/TypeTerrors/go_sync/internal/servers"
)

func backupCommand(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "keygen":
			return backupKeygen(args[1:])
		case "check":
			return backupCheck(args[1:], time.Now)
		}
	}
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: gosync backup --sync-folder DIR --state-dir STATE --out NEW.tar [--age-recipients FILE]")
		fmt.Fprintln(flags.Output(), "On a separate recovery computer: gosync backup keygen --out NEW-DIR")
		fmt.Fprintln(flags.Output(), "Check a protected copy: gosync backup check --help")
		flags.PrintDefaults()
	}
	folder := flags.String("sync-folder", "", "Shared folder of a stopped replica")
	state := flags.String("state-dir", "", "Private state directory for that replica")
	out := flags.String("out", "", "New archive outside the workspace and state. Keep the printed SHA-256 separately")
	var recipients []age.Recipient
	flags.Func("age-recipients", "Encrypt to the public keys in this age recipients file. Use .tar.age for the archive", keyFile(&recipients, age.ParsePostQuantumRecipients))
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *folder == "" || *state == "" || *out == "" || flags.NArg() != 0 {
		return fmt.Errorf("usage: gosync backup --sync-folder DIR --state-dir STATE --out NEW.tar [--age-recipients FILE]")
	}
	e, err := servers.OpenStoredEngine(*folder, *state)
	if err != nil {
		return err
	}
	defer e.Close()
	digest, err := e.Backup(*out, recipients...)
	if err != nil {
		return err
	}
	_, err = fmt.Println(digest)
	return err
}

func recoverCommand(args []string) error {
	flags := flag.NewFlagSet("recover", flag.ContinueOnError)
	archive := flags.String("archive", "", "Archive created by gosync backup")
	digest := flags.String("sha256", "", "Trusted SHA-256 from the backup run")
	out := flags.String("out", "", "New recovery directory outside all synced folders")
	var identities []age.Identity
	flags.Func("age-identity", "Decrypt with the offline age private key file", keyFile(&identities, age.ParseIdentities))
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *archive == "" || *digest == "" || *out == "" || flags.NArg() != 0 {
		return fmt.Errorf("usage: gosync recover --archive FILE --sha256 DIGEST --out NEW-DIR [--age-identity FILE]")
	}
	return servers.Recover(*archive, *digest, *out, identities...)
}

// An explicitly supplied but empty or malformed key file must never make
// an intended encrypted backup fall back to writing plaintext.
func keyFile[T any](dest *[]T, parse func(io.Reader) ([]T, error)) func(string) error {
	return func(path string) error {
		if path == "" || *dest != nil {
			return fmt.Errorf("supply one age key file path")
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("use a regular age key file")
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		keys, err := parse(f)
		if err != nil || len(keys) == 0 {
			return fmt.Errorf("invalid age key file for this operation, use the matching file from gosync backup keygen")
		}
		*dest = keys
		return nil
	}
}

func backupKeygen(args []string) error {
	flags := flag.NewFlagSet("backup keygen", flag.ContinueOnError)
	out := flags.String("out", "", "New private directory on the recovery computer, outside synced folders")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *out == "" || flags.NArg() != 0 {
		return fmt.Errorf("usage: gosync backup keygen --out NEW-DIR")
	}
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		return err
	}
	// Never leave a public recipient in the requested directory if a full
	// recovery drive prevented the matching secret from being saved.
	err = publish.Directory(*out, ".gosync-local-keys-", func(root *os.Root) error {
		if err := writeKey(root, "identity.key", identity.String()); err != nil {
			return err
		}
		return writeKey(root, "recipient.txt", identity.Recipient().String())
	})
	if err != nil {
		return err
	}
	_, err = fmt.Println("Keep identity.key offline. Give the backup replica only recipient.txt.")
	return err
}

func writeKey(root *os.Root, name, value string) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = io.WriteString(f, value+"\n"); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// time.Parse accepts single-digit hours, comma fractions and offsets like
// +00:60. Such typos in a recovery record can shift a deadline by hours.
var recoveryTime = regexp.MustCompile(`T\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)

// Use the trusted recovery point, not the file's modification time. Copying
// an old archive to new storage must never make a missed backup look current.
func backupCheck(args []string, clock func() time.Time) error {
	flags := flag.NewFlagSet("backup check", flag.ContinueOnError)
	archive := flags.String("archive", "", "Stored backup to read, including encrypted backups")
	digest := flags.String("sha256", "", "Trusted SHA-256 from the backup run")
	captured := flags.String("captured-at", "", "Time of the recovery point from a trusted record (RFC 3339)")
	maximum := flags.Duration("max-age", 0, "Maximum acceptable age of the recovery point, for example 75m")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *archive == "" || *digest == "" || *captured == "" || *maximum <= 0 || flags.NArg() != 0 {
		return fmt.Errorf("usage: gosync backup check --archive FILE --sha256 DIGEST --captured-at RFC3339 --max-age DURATION")
	}
	point, err := time.Parse(time.RFC3339, *captured)
	validStamp := err == nil && recoveryTime.MatchString(*captured)
	fresh := func(now time.Time) error {
		if !validStamp || point.After(now) {
			return fmt.Errorf("expected a valid past recovery point with a time zone")
		}
		if point.Before(now.Add(-*maximum)) {
			return fmt.Errorf("backup overdue: recovery point is older than %s", *maximum)
		}
		return nil
	}
	if err := fresh(clock()); err != nil {
		return err
	}
	if err := servers.CheckBackup(*archive, *digest); err != nil {
		return fmt.Errorf("backup check failed: %w", err)
	}
	// A slow read can cross the deadline. Report health at completion.
	if err := fresh(clock()); err != nil {
		return err
	}
	_, err = fmt.Println("Backup is current and SHA-256 matches.")
	return err
}
