package downloads

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

func TestPublishedFileAvailability(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "Song")
	if err := os.WriteFile(file, []byte("123"), 0600); err != nil {
		t.Fatal(err)
	}
	p := newPayload(dir, "Song", "", nil)
	token, err := p.stamp()
	if err != nil {
		t.Fatal(err)
	}
	j := &job{payload: p, rec: record{State: dm.Complete, PublishedID: token, Header: manifest{Total: 3}}}
	check := func(want string) {
		t.Helper()
		j.inspectPublished(false)
		if j.issue != want || j.rec.State != dm.Complete {
			t.Fatalf("stored=%q issue=%q, want issue=%q", j.rec.State, j.issue, want)
		}
	}
	check("")
	if err := os.Truncate(file, 1); err != nil {
		t.Fatal(err)
	}
	check(dm.Unavailable)
	if err := os.Rename(file, file+".old"); err != nil {
		t.Fatal(err)
	}
	check(dm.Removed)
	if err := os.WriteFile(file, []byte("123"), 0600); err != nil {
		t.Fatal(err)
	}
	check(dm.Unavailable)
}

func TestPublishedDirectoryInspection(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Album", "Nested"), 0700); err != nil {
		t.Fatal(err)
	}
	var files []dm.File
	for i := range 75 {
		name := fmt.Sprintf("Nested/Track%02d", i)
		files = append(files, dm.File{Name: name, Size: 1})
		if err := os.WriteFile(filepath.Join(dir, "Album", name), []byte{byte(i)}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := newPayload(dir, "Album", "", files)
	j := &job{payload: p, rec: record{State: dm.Complete}}
	last := filepath.Join(dir, p.name(74))
	if err := os.Rename(last, last+".old"); err != nil {
		t.Fatal(err)
	}
	j.inspectPublished(false)
	if j.issue != "" || j.inspectNext != 64 {
		t.Fatal("unbounded first scan")
	}
	j.inspectPublished(false)
	if j.issue != dm.Removed {
		t.Fatal("missed missing entry")
	}
	if err := os.Rename(last+".old", last); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(dir, p.name(0))
	if err := os.Truncate(first, 0); err != nil {
		t.Fatal(err)
	}
	j.inspectPublished(false)
	if j.issue != dm.Unavailable {
		t.Fatal("cleared partial directory before checking all entries")
	}
	if err := os.Truncate(first, 1); err != nil {
		t.Fatal(err)
	}
	j.inspectPublished(false)
	if j.issue != "" {
		t.Fatal("did not recognize restored directory")
	}
	if err := os.Remove(last); err != nil {
		t.Fatal(err)
	}
	j.inspectPublished(true)
	if j.issue != dm.Removed {
		t.Fatal("explicit retry must inspect every entry")
	}
}
