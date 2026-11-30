package servers

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplicaOnlyCommitRejectsRacingLocalChangeWithoutRevision(t *testing.T) {
	a, b := newFixture(t), newFixture(t)
	serve(t, a)
	write(t, a, "file", []byte("authoritative"))
	pull(t, b, a)
	b.e.replicaOnly = true
	previous := copyEntry(b.e.files["file"])
	beforeClock := b.e.clock
	next := copyEntry(previous)
	next.Revision++
	next.Version[next.Origin] = next.Revision
	// Even if the UI's cheap scan missed an edit with restored metadata, apply
	// fingerprints without its cache immediately before publishing a revision.
	if err := os.WriteFile(filepath.Join(b.dir, "file"), []byte("local changes"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := b.e.apply(next, previous, ""); err == nil {
		t.Fatal("replica overwrote a racing local edit")
	}
	if b.e.clock != beforeClock || !sameVersion(b.e.files["file"], previous) {
		t.Fatal("replica originated an authoritative local revision")
	}
	equalFile(t, b, "file", []byte("local changes"))
	if err := b.e.Scan(); err == nil {
		t.Fatal("replica scan did not report local drift")
	}
	if b.e.clock != beforeClock {
		t.Fatal("replica scan advanced its own revision clock")
	}
}
