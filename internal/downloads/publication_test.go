package downloads

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/testfs"
)

func finishedFixture(t *testing.T, m *Manager) (dm.Job, []byte) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "Sonata.bin")
	data := bytes.Repeat([]byte("piano"), 900001)
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	return waitJob(t, m, addTest(t, m, src), finished), data
}

func anotherVolume(t *testing.T, m *Manager, original location) location {
	t.Helper()
	roots := []string{os.Getenv("GOSYNC_TEST_VOLUME"), "/dev/shm"}
	for _, root := range roots {
		if root == "" {
			continue
		}
		dir, err := os.MkdirTemp(root, "gosync-test-")
		if err != nil {
			continue
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		to, err := m.bind(location{Folder: dir, Label: "External"}, false, 0)
		if err == nil && to.Volume.Device != original.Volume.Device {
			return to
		}
	}
	t.Skip("set GOSYNC_TEST_VOLUME to a second writable filesystem")
	return location{}
}

func expectMoved(t *testing.T, m *Manager, before dm.Job, folder string, data []byte) dm.Job {
	t.Helper()
	want := testfs.RealDir(t, folder)
	after := waitJob(t, m, before.ID, func(j dm.Job) bool { return j.State == dm.Complete && j.Path != before.Path })
	if got := filepath.Dir(after.Path); got != want {
		t.Fatalf("published in %q, want %q", got, want)
	}
	checkFile(t, after.Path, data)
	if before.Digest != after.Digest {
		t.Fatal("changed digest")
	}
	for end := time.Now().Add(5 * time.Second); ; {
		if _, err := os.Stat(before.Path); os.IsNotExist(err) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("did not clean up original", m.lookup(before.ID).snapshot())
		}
		time.Sleep(10 * time.Millisecond)
	}
	return after
}

func TestFinishedMovesConfirmPreserveAndServe(t *testing.T) {
	cfg := testConfig(t)
	m := openTest(t, cfg)
	job, data := finishedFixture(t, m)
	// Keep the supplied spelling distinct from the stored path on Linux too.
	same := t.TempDir() + string(filepath.Separator) + "."
	old, err := os.Stat(job.Path)
	if err != nil {
		t.Fatal(err)
	}
	collision := filepath.Join(same, job.Name)
	if err := os.WriteFile(collision, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	move := dm.Request{Action: "move", ID: job.ID, Folder: same}
	if _, err := m.Action(t.Context(), move); err == nil {
		t.Fatal("moved without confirmation")
	}
	checkFile(t, job.Path, data)
	move.Confirm = true
	if _, err := m.Action(t.Context(), move); err != nil {
		t.Fatal(err)
	}
	job = expectMoved(t, m, job, same, data)
	info, err := os.Stat(job.Path)
	if err != nil || !os.SameFile(info, old) {
		t.Fatal("same-volume move copied the whole file", err)
	}
	checkFile(t, collision, []byte("keep"))
	if filepath.Base(job.Path) != "Sonata (1).bin" {
		t.Fatal("unexpected collision name", job.Path)
	}

	// A missing second filesystem skips only this part of the test.
	t.Run("another-volume", func(t *testing.T) {
		j := m.lookup(job.ID)
		j.mu.Lock()
		from := j.rec.Assigned
		j.mu.Unlock()
		target := anotherVolume(t, m, from)
		move.Folder = target.Folder
		if _, err := m.Action(t.Context(), move); err != nil {
			t.Fatal(err)
		}
		moved := expectMoved(t, m, job, target.Folder, data)
		m.Close()
		restored := openTest(t, cfg)
		j = restored.lookup(moved.ID)
		if j.snapshot().Path != moved.Path {
			t.Fatal("lost serving path")
		}
		j.mu.Lock()
		p, h := j.payload, j.rec.Header
		j.mu.Unlock()
		buf := make([]byte, dm.ChunkSize)
		if _, err := p.checked(h, 0, buf); err != nil || !bytes.Equal(buf, data[:len(buf)]) {
			t.Fatal("cannot relay from new volume", err)
		}
	})
}

// Recreate the exact durable state of each interruption. No mocks of rename,
// the destination filesystem, signed proofs or the normal recovery worker.
func TestMoveJournalRecovery(t *testing.T) {
	for _, scenario := range []string{"mid-copy", "collision", "after-rename", "before-cleanup", "edited-original", "edited-new", "replaced-new"} {
		t.Run(scenario, func(t *testing.T) {
			cfg := testConfig(t)
			m := openTest(t, cfg)
			before, data := finishedFixture(t, m)
			m.Close()
			j := m.lookup(before.ID)
			r, p := j.rec, j.payload
			to := anotherVolume(t, m, r.Assigned)
			mv := newMove(to, true)
			oldID, err := p.stamp()
			if err != nil {
				t.Fatal(err)
			}
			mv.SourceID = oldID
			stage := p.at(to, mv.Stage)
			if err = stage.prepare(); err != nil {
				t.Fatal(err)
			}
			if err = stage.writeAt(data[:dm.ChunkSize], 0, true); err != nil {
				t.Fatal(err)
			}
			checkFile(t, before.Path, data)
			j.rec.Move = mv
			j.rec.State = dm.Moving
			if scenario != "mid-copy" {
				if err = copyVerified(t.Context(), p, stage, r.Header); err != nil {
					t.Fatal(err)
				}
				mv.Candidate = before.Name
				mv.Token, err = stage.stamp()
				if err != nil {
					t.Fatal(err)
				}
			}
			if err = j.saveLocked(); err != nil {
				t.Fatal(err)
			}
			final := filepath.Join(to.Folder, before.Name)
			switch scenario {
			case "mid-copy":
			case "collision":
				if err = os.WriteFile(final, []byte("another file"), 0600); err != nil {
					t.Fatal(err)
				}
			default:
				if err = m.publishAt(r.Header.Origin, to, mv.Stage, to, mv.Candidate); err != nil {
					t.Fatal(err)
				}
				checkFile(t, before.Path, data)
				checkFile(t, final, data)
				if scenario != "after-rename" {
					j.rec.Previous = &previousCopy{From: r.Assigned, Name: r.FinalName, Token: oldID}
					j.rec.Move = nil
					j.rec.Assigned, j.rec.Folder = to, to.Folder
					j.rec.PublishedID = mv.Token
					j.rec.State = dm.Complete
					if err = j.saveLocked(); err != nil {
						t.Fatal(err)
					}
					if scenario == "edited-original" {
						if err = os.WriteFile(before.Path, []byte("my edit"), 0600); err != nil {
							t.Fatal(err)
						}
					}
					if scenario == "replaced-new" {
						if err = os.Rename(final, final+".saved"); err != nil {
							t.Fatal(err)
						}
						if err = os.WriteFile(final, data, 0600); err != nil {
							t.Fatal(err)
						}
					}
					if scenario == "edited-new" {
						if err = os.WriteFile(final, []byte("my edit"), 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			m = openTest(t, cfg)
			if scenario == "replaced-new" {
				waitJob(t, m, before.ID, func(j dm.Job) bool { return j.State == dm.Unavailable && j.Error != "" })
				checkFile(t, before.Path, data)
				checkFile(t, final, data)
				return
			}
			if scenario == "edited-original" || scenario == "edited-new" {
				waitJob(t, m, before.ID, func(j dm.Job) bool { return j.Error != "" })
				if scenario == "edited-original" {
					checkFile(t, before.Path, []byte("my edit"))
					checkFile(t, final, data)
				} else {
					checkFile(t, before.Path, data)
					checkFile(t, final, []byte("my edit"))
				}
				return
			}
			expectMoved(t, m, before, to.Folder, data)
			if scenario == "collision" {
				checkFile(t, final, []byte("another file"))
			}
		})
	}
}

func TestPublicationRechecksGrantAndPinnedDirectory(t *testing.T) {
	m := openTest(t, testConfig(t))
	origin := fingerprint([]byte("atlas"))
	other := fingerprint([]byte("studio"))
	d := editBook(t, m, dm.DestinationRequest{Action: "add", Path: t.TempDir(), Label: "Movies", Senders: []string{origin}}).Entries[0]
	to := m.current().Entries[0].location
	file := filepath.Join(to.Folder, "new")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.publishAt(other, to, "new", to, "other"); err != errPublicationDenied {
		t.Fatal("published for a different sender", err)
	}
	substitute, err := m.bind(location{ID: to.ID, Folder: t.TempDir()}, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.publishAt(origin, to, "new", substitute, "alternate"); err != errPublicationDenied {
		t.Fatal("accepted a different directory", err)
	}
	editBook(t, m, dm.DestinationRequest{Action: "revoke", ID: d.ID, Senders: []string{origin}})
	if err := m.publishAt(origin, to, "new", to, "final"); err != errPublicationDenied {
		t.Fatal("published after revocation", err)
	}
	editBook(t, m, dm.DestinationRequest{Action: "allow", ID: d.ID, Senders: []string{origin}})
	if err := m.publishAt(origin, to, "new", to, "final"); err != nil {
		t.Fatal(err)
	}
}
