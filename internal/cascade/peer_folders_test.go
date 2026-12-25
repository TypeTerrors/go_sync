package cascade

import (
	"context"
	"errors"
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type folderClient struct {
	testClient
	seen []dm.SettingsRequest
}

func (c *folderClient) PeerSettings(_ context.Context, q dm.SettingsRequest) (dm.PeerSettings, error) {
	c.seen = append(c.seen, q)
	out := dm.PeerSettings{Receiver: q.Peer, YOLO: true, Mode: "automatic", CanChangeMode: true,
		Revision: "before", InboxPath: "/home/Studio/Downloads"}
	switch {
	case q.Browse != nil:
		p := &dm.FolderPage{Path: q.Browse.Path, FreeBytes: -1}
		out.Folder = p
		switch p.Path {
		case "":
			p.Entries = []string{"/home/Studio", "/mnt"}
		case "/mnt":
			p.Entries = []string{"Media"}
		case "/mnt/Media":
			p.Entries = []string{"Movies", "TV Shows"}
		case "/mnt/Media/Movies":
			p.Entries = []string{"Archive", "Upcoming"}
			p.SelectToken, p.CreateToken = "movies", "inside-movies"
		case "/home/Studio":
			p.CreateToken = "parent"
			p.Entries, p.Next = []string{"Art", "Books"}, "Books"
			if q.Browse.After == p.Next {
				p.Entries, p.Next = []string{"Work"}, ""
			}
		default:
			p.SelectToken, p.CreateToken = "select", "child"
		}
	case q.Edit != nil:
		out.Revision, out.InboxPath = "after", q.Edit.Value
	}
	return out, nil
}

func TestYOLOInboxWithSubfolders(t *testing.T) {
	for _, key := range []tea.KeyType{tea.KeyEnter, tea.KeySpace} {
		m := reference(t)
		c := &folderClient{}
		m.client, m.width, m.height = c, 72, 20
		m.snap.LAN = "yolo"
		p := dm.Peer{ID: "desktop", Name: "Studio", Online: true}
		receivingStep(&m, m.openPeerSettings(p)())
		browse := func(keys ...tea.KeyType) {
			t.Helper()
			cmd := pressMenuKey(t, &m, keys...)
			if cmd == nil {
				t.Fatal("missing folder request", m.View())
			}
			receivingStep(&m, cmd())
		}
		browse(tea.KeyDown, tea.KeyEnter)
		browse(tea.KeyDown, tea.KeyEnter)
		browse(tea.KeySpace)
		if m.remote.review || !strings.Contains(m.View(), "Browse only") {
			t.Fatal("unselectable mount offered for review")
		}
		browse(key)
		if key == tea.KeyEnter {
			screen := ansi.Strip(m.View())
			for _, want := range []string{"› Use this folder", "Archive/", "Upcoming/", "Review folder"} {
				if !strings.Contains(screen, want) {
					t.Fatal("missing", want, screen)
				}
			}
			browse(tea.KeyDown, tea.KeyEnter)
			browse(tea.KeyLeft)
			if !strings.Contains(ansi.Strip(m.View()), "› Archive/") {
				t.Fatal("lost child selection on return", m.View())
			}
			pressMenuKey(t, &m, tea.KeyUp, tea.KeyEnter)
		}
		r := &m.remote
		if !r.review || r.draft.ID != "movies" || r.draft.Value != "/mnt/Media/Movies" {
			t.Fatal("selected a descendant or wrong token", m.View())
		}
		pressMenuKey(t, &m, tea.KeyEsc)
		for _, q := range c.seen {
			if q.Edit != nil {
				t.Fatal("changed the remote inbox before confirmation")
			}
		}
		peerSettingRune(&m, "u")
		receivingStep(&m, peerSettingRune(&m, "a")())
		q := c.seen[len(c.seen)-1]
		if q.Peer != p.ID || q.Revision != "before" || q.Edit.ID != "movies" || q.Edit.Value != "/mnt/Media/Movies" {
			t.Fatal("wrong parent or receiver", q)
		}
	}
}

func TestYOLOHighlightedFolderNeedsCurrentReceiverApproval(t *testing.T) {
	const parent = "/mnt/Media"
	for _, scenario := range []string{"canceled", "different peer", "stale revision", "other path", "no token", "current inbox"} {
		t.Run(scenario, func(t *testing.T) {
			m := reference(t)
			c := &folderClient{}
			m.client, m.width, m.height, m.page = c, 72, 20, pagePeerSettings
			m.remote = peerSettingsPage{
				peer:     dm.Peer{ID: "desktop", Name: "Studio", Online: true},
				settings: dm.PeerSettings{YOLO: true, Revision: "before", InboxPath: "/home/Studio/Downloads"},
				browser: &peerFolderBrowser{
					trail: []peerFolderPosition{{query: dm.FolderQuery{Path: parent}}},
					page:  &dm.FolderPage{Path: parent, Entries: []string{"Movies"}},
				},
			}
			if scenario == "current inbox" {
				m.remote.settings.InboxPath = parent + "/Movies"
			}
			read := pressMenuKey(t, &m, tea.KeySpace)
			if read == nil || m.remote.review || peerSettingRune(&m, "a") != nil {
				t.Fatal("offered to apply before receiving permission")
			}
			if scenario == "canceled" {
				pressMenuKey(t, &m, tea.KeyEsc)
			}
			reply := read().(peerSettingsResult)
			switch scenario {
			case "different peer":
				reply.settings.Receiver = "another-desktop"
			case "stale revision":
				reply.settings.Revision = "after"
			case "other path":
				reply.settings.Folder.Path += "/Archive"
			case "no token":
				reply.settings.Folder.SelectToken = ""
			case "current inbox":
				reply.settings.InboxPath = m.remote.settings.InboxPath
			}
			receivingStep(&m, reply)
			if m.remote.review || m.remote.draft != nil || peerSettingRune(&m, "a") != nil {
				t.Fatal("unsafe folder reached review or apply", m.View())
			}
			if len(c.seen) != 1 || c.seen[0].Edit != nil || c.seen[0].Browse == nil || c.seen[0].Browse.Path != parent+"/Movies" {
				t.Fatal("expected one read for the highlighted folder", c.seen)
			}
		})
	}
}

func TestYOLOPeerFolders(t *testing.T) {
	for _, size := range [][2]int{{72, 20}, {96, 28}} {
		m := reference(t)
		c := &folderClient{}
		m.client, m.width, m.height = c, size[0], size[1]
		m.snap.LAN = "yolo"
		p := dm.Peer{ID: "desktop", Name: "Studio", Online: true}
		receivingStep(&m, m.openPeerSettings(p)())
		if !strings.Contains(ansi.Strip(m.View()), "YOLO") {
			t.Fatal("group authority missing")
		}
		late := pressMenuKey(t, &m, tea.KeyDown, tea.KeyEnter)
		pressMenuKey(t, &m, tea.KeyEsc)
		receivingStep(&m, late())
		if m.remote.browser != nil || m.remote.loading {
			t.Fatal("late reply reopened the picker")
		}
		nav := func(k tea.KeyType, label string) {
			t.Helper()
			cmd := pressMenuKey(t, &m, k)
			if cmd == nil {
				t.Fatal("expected browser request", k)
			}
			receivingStep(&m, cmd())
			if !strings.Contains(ansi.Strip(m.View()), label) {
				t.Fatal("missing", label, m.View())
			}
		}
		nav(tea.KeyEnter, "Starting places")
		nav(tea.KeyRight, "Books/")
		nav(tea.KeyPgDown, "Work/")
		nav(tea.KeyPgUp, "Art/")
		nav(tea.KeyPgDown, "Work/")
		nav(tea.KeyEnter, "Use this folder")
		nav(tea.KeyBackspace, "Work/")
		nav(tea.KeyLeft, "Starting places")
		nav(tea.KeyEnter, "Art/")
		peerSettingRune(&m, "n")
		peerSettingRune(&m, "../unsafe")
		pressMenuKey(t, &m, tea.KeyEnter)
		if m.remote.review || !strings.Contains(m.View(), "without slashes") {
			t.Fatal("traversal reached review")
		}
		pressMenuKey(t, &m, tea.KeyCtrlU)
		peerSettingRune(&m, "LaunchAgents")
		pressMenuKey(t, &m, tea.KeyEnter)
		if m.remote.review || !strings.Contains(m.View(), "unprotected") {
			t.Fatal("protected name reached review")
		}
		pressMenuKey(t, &m, tea.KeyCtrlU)
		peerSettingRune(&m, "Team  copies")
		pressMenuKey(t, &m, tea.KeyEnter)
		if !m.remote.review || !strings.Contains(m.View(), "/home/Studio/Team  copies") {
			t.Fatal("review lost the exact name", m.View())
		}
		pressMenuKey(t, &m, tea.KeyEsc, tea.KeyEsc)
		nav(tea.KeyEnter, "Use this folder")
		peerSettingRune(&m, "u")
		pressMenuKey(t, &m, tea.KeyEnter)
		if !m.remote.review || m.remote.applying {
			t.Fatal("review boundary ignored")
		}
		for _, request := range c.seen {
			if request.Edit != nil || request.Browse != nil && request.Revision != "before" {
				t.Fatal("browse changed the receiver or skipped a revision")
			}
		}
		apply := peerSettingRune(&m, "a")
		if apply == nil || peerSettingRune(&m, "a") != nil {
			t.Fatal("expected a single write")
		}
		receivingStep(&m, apply())
		q := c.seen[len(c.seen)-1]
		if q.Edit.Kind != "folder" || q.Edit.ID != "select" || q.Edit.Value != "/home/Studio/Art" ||
			q.Peer != p.ID || q.Revision != "before" || !strings.Contains(m.View(), "Applied on Studio") {
			t.Fatal("incorrect folder confirmation", m.View())
		}
	}
}

func TestYOLOCreateRefreshesOnlyTheConfirmedParent(t *testing.T) {
	const parent, child = "/home/Studio", "Team"
	for _, scenario := range []string{"found", "earlier page", "offline", "revoked", "stale", "different peer", "wrong path", "lost confirmation", "removed", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			m := reference(t)
			c := &folderClient{}
			m.client, m.width, m.height = c, 72, 20
			m.snap.LAN = "yolo"
			peer := dm.Peer{ID: "desktop", Name: "Studio", Online: true}
			receivingStep(&m, m.openPeerSettings(peer)())
			for _, keys := range [][]tea.KeyType{{tea.KeyDown, tea.KeyEnter}, {tea.KeyEnter}, {tea.KeyPgDown}} {
				receivingStep(&m, pressMenuKey(t, &m, keys...)())
			}
			// Start on the second page. The new name can sort on either side
			// of the current cursor, and the receiver will issue a new revision.
			name := child
			if scenario == "earlier page" {
				name = "Atlas"
			}
			peerSettingRune(&m, "n")
			peerSettingRune(&m, name)
			pressMenuKey(t, &m, tea.KeyEnter)
			write := peerSettingRune(&m, "a")().(peerSettingsResult)
			if scenario == "lost confirmation" {
				write.err = errors.New("result unknown")
			}
			read := receivingStep(&m, write)
			if scenario == "lost confirmation" {
				if read != nil || m.remote.browser != nil || !strings.Contains(m.View(), "result unknown") {
					t.Fatal("unconfirmed creation triggered a listing", m.View())
				}
				return
			}
			if read == nil || m.remote.draft != nil || m.remote.applying || strings.Contains(m.View(), "Work/") {
				t.Fatal("did not return to a fresh parent read", m.View())
			}
			fetch := func(cmd tea.Cmd, after string) peerSettingsResult {
				t.Helper()
				result := cmd().(peerSettingsResult)
				q := c.seen[len(c.seen)-1]
				if q.Peer != peer.ID || q.Edit != nil || q.Revision != "after" ||
					q.Browse == nil || q.Browse.Path != parent || q.Browse.After != after {
					t.Fatal("refresh used a different path, revision, peer or write", q)
				}
				result.settings.Revision = "after"
				result.settings.InboxPath = parent + "/" + name
				return result
			}
			first := fetch(read, "")
			switch scenario {
			case "offline":
				first.err = errors.New("offline")
			case "revoked":
				first.settings.YOLO = false
			case "stale":
				first.settings.Revision = "before"
			case "different peer":
				first.settings.Receiver = "another"
			case "wrong path":
				first.settings.Folder.Path += "/child"
			case "cancel":
				pressMenuKey(t, &m, tea.KeyEsc)
			case "earlier page":
				first.settings.Folder.Entries = []string{"Art", name, "Books"}
			}
			next := receivingStep(&m, first)
			switch scenario {
			case "found", "removed":
				if next == nil || !m.remote.loading {
					t.Fatal("did not follow the same parent's next cursor")
				}
				last := fetch(next, "Books")
				last.settings.Folder.SelectToken = "parent-token"
				if scenario == "found" {
					last.settings.Folder.Entries = []string{name, "Work"}
				}
				if receivingStep(&m, last) != nil {
					t.Fatal("unexpected extra read")
				}
			case "earlier page":
				if next != nil {
					t.Fatal("enumerated past the new folder")
				}
			case "cancel":
				if next != nil || m.remote.browser != nil || m.remote.loading {
					t.Fatal("late response reopened the picker")
				}
				return
			default:
				if next != nil || m.remote.browser != nil || !strings.Contains(m.View(), "Folder refresh failed") ||
					strings.Contains(m.View(), "Work/") || peerSettingRune(&m, "a") != nil {
					t.Fatal("unverified listing shown or write repeated", m.View())
				}
				return
			}
			view := ansi.Strip(m.View())
			if scenario == "removed" {
				if !strings.Contains(view, "no longer listed") || strings.Contains(view, name+"/") {
					t.Fatal("invented a row after removal", view)
				}
			} else if !strings.Contains(view, "› "+name+"/") || !strings.Contains(view, "Applied on Studio") {
				t.Fatal("missing confirmed folder or highlight", view)
			}
		})
	}
}

func TestYOLOHiddenInboxAndUnavailableStorage(t *testing.T) {
	m := reference(t)
	m.width, m.height, m.page = 72, 20, pagePeerSettings
	m.remote = peerSettingsPage{
		peer: dm.Peer{ID: "studio", Name: "Studio"}, row: 1,
		settings: dm.PeerSettings{YOLO: true, CanChangeMode: true, Revision: "one"},
	}
	if !strings.Contains(m.View(), "Path hidden by receiver") {
		t.Fatal("missing current path was ambiguous", m.View())
	}
	m.remote.browser = &peerFolderBrowser{page: &dm.FolderPage{}, trail: []peerFolderPosition{{}}}
	if !strings.Contains(m.View(), "No available locations") || peerSettingRune(&m, "u") != nil || m.remote.review {
		t.Fatal("empty starting places allowed selection", m.View())
	}
	m.remote.browser.page = &dm.FolderPage{Path: "/home/Studio/Inbox", SelectToken: "token"}
	peerSettingRune(&m, "u")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Path hidden by receiver") || !strings.Contains(view, "/home/Studio/Inbox") {
		t.Fatal("missing hidden path warning in review", view)
	}
}

func TestYOLOLongPathsNeedFullReview(t *testing.T) {
	m := reference(t)
	m.width, m.height, m.page = 72, 20, pagePeerSettings
	long := "/home/Studio/" + strings.Repeat("Pictures/長い名前/", 32) + "FINAL"
	m.remote = peerSettingsPage{
		peer: dm.Peer{ID: "studio", Name: "Studio"}, row: 1,
		settings: dm.PeerSettings{YOLO: true, InboxPath: "/home/Studio/Inbox", Revision: "one"},
		browser:  &peerFolderBrowser{page: &dm.FolderPage{Path: long, SelectToken: "token"}, trail: []peerFolderPosition{{}}},
	}
	peerSettingRune(&m, "u")
	if peerSettingRune(&m, "a") != nil || !strings.Contains(m.View(), "Scroll to the end") {
		t.Fatal("applied a clipped path")
	}
	_, end := m.folderReview()
	for range end {
		pressMenuKey(t, &m, tea.KeyDown)
	}
	if !strings.Contains(ansi.Strip(m.View()), "FINAL") || peerSettingRune(&m, "a") == nil {
		t.Fatal("could not review the full path", m.View())
	}
}

func TestYOLOWizardRequiresMaskedPassword(t *testing.T) {
	w := newWizard(t.Context(), SetupOptions{}, false)
	w.Update(tea.WindowSizeMsg{Width: 72, Height: 20})
	for _, key := range []string{"2", "down", "down", "down", " ", "enter"} {
		wizardKey(w, key)
	}
	if w.review || w.plan().Trust != YOLO || w.plan().Receive != "automatic" || w.fields()[w.row].name != "Password" {
		t.Fatal("password was optional or the default role changed")
	}
	for _, key := range []string{" ", "secret-fixture", "enter", "enter"} {
		wizardKey(w, key)
		if strings.Contains(w.View(), "secret-fixture") {
			t.Fatal("password displayed")
		}
	}
	if !w.review || !strings.Contains(w.View(), "Apply YOLO") || !strings.Contains(w.View(), "browse folder names") {
		t.Fatal("no consent to shared controls", w.View())
	}
	for _, key := range []string{"esc", "2", "up", "up", " "} {
		wizardKey(w, key)
	}
	if w.plan().Trust != NamedLAN || w.plan().Phrase != "" {
		t.Fatal("reused a password in a different group")
	}
}

func TestYOLOSetupKeepsChosenRole(t *testing.T) {
	w := newWizard(t.Context(), SetupOptions{}, false)
	w.Update(tea.WindowSizeMsg{Width: 72, Height: 20})
	for _, key := range []string{"2", "up", "up", "up", " ", "2", "down", "down", "down", " "} {
		wizardKey(w, key)
	}
	if w.plan().Receive != "" || !strings.Contains(ansi.Strip(w.View()), "● Send only") {
		t.Fatal("selecting YOLO changed sender into a service", w.View())
	}
	for _, key := range []string{"down", " ", "private fixture", "enter", "enter"} {
		wizardKey(w, key)
	}
	v := ansi.Strip(w.View())
	if !w.review || !strings.Contains(v, "Send only") || !strings.Contains(v, "cannot browse") || strings.Contains(v, "receiving continues") {
		t.Fatal("misleading sender review", v)
	}
}
