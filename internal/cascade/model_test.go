package cascade

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
	lip "github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Keep a deterministic version of the four-device reference layout. The
// production layout code consumes exactly the same snapshots from local IPC.
func reference(t *testing.T) model {
	t.Helper()
	settings, err := catalog.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(context.Background(), nil, settings, nil)
	m.input.Blur()
	m.query = "sintel"
	m.input.SetValue(m.query)
	m.submitted = true
	titles := []string{"Sintel (2010)  •  1080p BluRay", "Sintel  •  4K UHD HEVC", "Sintel (2010)  •  720p", "Sintel  •  Original score", "Sintel  •  Behind the scenes", "Sintel  •  Director commentary", "Sintel  •  1080p WebM", "Sintel  •  Stereo 3D", "Sintel  •  Production files", "Sintel  •  Concept artwork"}
	for i, name := range titles {
		m.results = append(m.results, catalog.Result{Title: name, Provider: "YTS", Categories: []string{"Movies"}, Link: fmt.Sprint(i), Size: []int64{12e8, 48e8, 645e6, 142e6, 820e6, 382e6, 895e6, 23e8, 61e8, 98e6}[i], Seeds: []int{842, 316, 218, 96, 43, 38, 27, 21, 16, 12}[i]})
	}
	m.filter("")
	j := dm.Job{ID: "first", Name: "Big Buck Bunny  •  4K", Origin: "MacBook Pro", Kind: "HTTPS", Total: 2e9, State: dm.Running}
	for i, name := range []string{"MacBook Pro", "Studio", "Mini", "ThinkPad"} {
		n := []int{1298, 1202, 916, 573}[i]
		p := dm.Progress{Peer: dm.Peer{ID: name, Name: name, Online: true, Mode: "automatic", Latency: time.Duration([]int{0, 2, 4, 9}[i]) * time.Millisecond}, Parent: []string{"", "MacBook Pro", "Studio", "MacBook Pro"}[i], State: dm.Running, Bytes: int64(n) * dm.ChunkSize, Rate: []int64{248e5, 182e5, 124e5, 86e5}[i]}
		for k := 0; k < n; k++ {
			p.Verified.Set(k)
		}
		p.Receiving.Set(n)
		j.Progress = append(j.Progress, p)
	}
	snapshot := dm.Snapshot{Device: j.Progress[0].Peer, Jobs: []dm.Job{j}, Down: 248e5, Up: 268e5}
	for _, p := range j.Progress[1:] {
		snapshot.Peers = append(snapshot.Peers, p.Peer)
	}
	m.refresh(snapshot)
	return m
}

// In narrow windows the peer list temporarily replaces the main view. Return
// from it before continuing the same key sequence as in the wide layout.
func referenceKey(t *testing.T, m *model, key string) {
	t.Helper()
	if key != "b" {
		m.key(key)
		return
	}
	before := m.View()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	*m = next.(model)
	if m.width >= 92 && m.height >= 24 {
		return
	}
	if m.page != pagePeers || !strings.Contains(ansi.Strip(m.View()), "Peers") {
		t.Fatalf("missing compact peer list at %d×%d", m.width, m.height)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	*m = next.(model)
	if m.View() != before {
		t.Fatalf("closing peers changed the live view at %d×%d", m.width, m.height)
	}
}

func TestReferenceLayouts(t *testing.T) {
	for _, size := range [][2]int{{92, 27}, {92, 24}, {80, 24}, {72, 20}, {140, 40}} {
		m := reference(t)
		m.width, m.height = size[0], size[1]
		for _, key := range []string{"", "b", "1", "3", "down", "down", "enter", "s", "esc", "?", "esc", "2", "b"} {
			referenceKey(t, &m, key)
			view := m.View()
			if lip.Width(view) != m.width || lip.Height(view) != m.height {
				t.Fatalf("%v after %q: got %d x %d", size, key, lip.Width(view), lip.Height(view))
			}
			plain := ansi.Strip(view)
			if strings.Contains(plain, "Search sources") {
				if !strings.Contains(plain, "7 of 7 enabled") {
					t.Fatal("missing sources")
				}
			} else if !m.help {
				if !strings.Contains(plain, "sintel") || !strings.Contains(plain, "Big Buck Bunny") {
					t.Fatalf("navigation lost query or job after %q: %s", key, plain)
				}
				if m.layout == transferView && !strings.Contains(plain, "└─ Mini") {
					t.Fatal("second hop missing")
				}
				if strings.Contains(plain, "YTS") {
					t.Fatal("provider leaked onto main screen")
				}
			}
		}
	}
}

func TestSourceSettingsAndFocus(t *testing.T) {
	m := reference(t)
	m.key("s")
	m.key("down")
	m.key(" ")
	m.key("esc")
	if m.settings.Disabled["YTS"] {
		t.Fatal("Esc applied draft")
	}
	m.submitted = false
	m.key("s")
	m.key(" ")
	m.key("enter")
	if !m.settings.Disabled["YTS"] {
		t.Fatal("source toggle was lost")
	}
	m.key("/")
	for _, r := range " 123" {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(model)
	}
	if m.layout != splitView || !strings.Contains(m.input.Value(), "123") {
		t.Fatal("navigation intercepted search text")
	}
}

func TestChunkMapPreservesGaps(t *testing.T) {
	var p dm.Progress
	for _, i := range []int{0, 1, 3, 6, 7} {
		p.Verified.Set(i)
	}
	p.Receiving.Set(5)
	if got := ansi.Strip(chunkMap(p, 0, 8, 4, mint)); got != "▮┆┆▮" {
		t.Fatalf("out-of-order chunks rendered as %q", got)
	}
}
