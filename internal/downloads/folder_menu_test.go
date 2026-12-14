//go:build darwin || linux

package downloads

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/testfs"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func yoloFixture(t *testing.T) (*Manager, string, context.Context) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"gosync"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		KeyUsage:    x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	home := testfs.RealDir(t, t.TempDir())
	t.Setenv("HOME", home)
	cfg := testConfig(t)
	cfg.LAN, err = autolan.NewYOLO(tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, make([]byte, 32), nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Lifetime = peerprofile.NewLifetime(false, nil)
	cfg.Folder = filepath.Join(home, "Downloads")
	cfg.StateDir = filepath.Join(home, "Private")
	cfg.Reserved = []string{filepath.Join(home, "Sync")}
	managed := filepath.Join(home, "Managed")
	if err := os.Mkdir(managed, 0700); err != nil {
		t.Fatal(err)
	}
	cfg.Destinations, cfg.Origins = "Declared="+managed, "*"
	ctx, _ := testSender(t, "laptop")
	return openTest(t, cfg), home, ctx
}

func folderRead(t *testing.T, m *Manager, ctx context.Context, rev, folder, after string, want codes.Code) *dm.FolderPage {
	t.Helper()
	q := &pb.PeerSettingsRequest{Receiver: m.cfg.Device.ID, Revision: rev, Browse: &pb.PeerFolderQuery{Path: folder, After: after}}
	reply, err := (&service{host: m}).PeerSettings(ctx, q)
	if status.Code(err) != want {
		t.Fatalf("browse, expected %v, got %v", want, err)
	}
	if want != codes.OK {
		if reply != nil {
			t.Fatal("leaked data on failure")
		}
		return nil
	}
	r := dm.SettingsRequest{Peer: q.Receiver, Revision: rev, Browse: &dm.FolderQuery{Path: folder, After: after}}
	out, ok := readSettings(r, reply)
	if !ok || out.Folder == nil || !out.YOLO {
		t.Fatal("invalid browse response")
	}
	return out.Folder
}

func TestYOLOFolderBoundaryAndPages(t *testing.T) {
	m, home, ctx := yoloFixture(t)
	for _, name := range []string{"Visible", ".ssh", ".config", "Library", "Tool.app", "Sync", "bad\nname", "two  spaces"} {
		if err := os.Mkdir(filepath.Join(home, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "file.txt"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	outside := testfs.RealDir(t, t.TempDir())
	if err := os.Symlink(outside, filepath.Join(home, "Alias")); err != nil {
		t.Fatal(err)
	}
	view := remoteEdit(t, m, ctx, "", nil, codes.OK)
	if !view.Yolo || !view.CanChangeMode || view.InboxPath != m.cfg.Folder || len(m.current().Admin.Grants) != 0 || len(view.Destinations) != 0 {
		t.Fatal("group authority should not require grants")
	}
	rev := view.Revision
	places := folderRead(t, m, ctx, rev, "", "", codes.OK)
	if len(places.Entries) == 0 || places.Entries[0] != home || places.SelectToken != "" || places.CreateToken != "" {
		t.Fatal("bad starting places", places)
	}
	page := folderRead(t, m, ctx, rev, home, "", codes.OK)
	if !slices.Equal(page.Entries, []string{"Visible", "two  spaces"}) || page.SelectToken != "" || page.CreateToken == "" {
		t.Fatal("unexpected entries or home directory selectable", page.Entries)
	}
	for _, dir := range []string{"/", "/etc", outside, home + "/../escape", home + "/Alias", home + "/Alias/child",
		home + "/.ssh", home + "/Library", home + "/Private", home + "/Sync", home + "/Managed", home + "/file.txt", home + "/Visible/"} {
		folderRead(t, m, ctx, rev, dir, "", codes.FailedPrecondition)
	}
	folderRead(t, m, ctx, "", home, "", codes.Aborted)
	folderRead(t, m, ctx, rev, home, "../", codes.FailedPrecondition)
	sub := filepath.Join(home, "Visible")
	var expected []string
	for i := range maxFolderPage*2 + 3 {
		name := fmt.Sprintf("Group %03d", i)
		if err := os.Mkdir(filepath.Join(sub, name), 0700); err != nil {
			t.Fatal(err)
		}
		expected = append(expected, name)
	}
	var got []string
	for after := ""; ; {
		page := folderRead(t, m, ctx, rev, sub, after, codes.OK)
		if page.Parent != home || page.FreeBytes < 1 || page.SelectToken == "" || len(page.Entries) > maxFolderPage {
			t.Fatal("unusable page")
		}
		got = append(got, page.Entries...)
		if page.Next == "" {
			break
		}
		after = page.Next
	}
	if !slices.Equal(got, expected) {
		t.Fatal("page skipped or repeated a directory")
	}
}

func TestYOLOFolderPinAndRestart(t *testing.T) {
	m, home, ctx := yoloFixture(t)
	other, _ := testSender(t, "studio")
	target := filepath.Join(home, "Chosen")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	rev := remoteEdit(t, m, ctx, "", nil, codes.OK).Revision
	page := folderRead(t, m, ctx, rev, target, "", codes.OK)
	choose := &dm.PeerEdit{Kind: "folder", Value: target, ID: page.SelectToken}
	remoteEdit(t, m, other, rev, choose, codes.FailedPrecondition)
	remoteEdit(t, m, ctx, rev, &dm.PeerEdit{Kind: "mkdir", ID: page.SelectToken, Value: target + "/new"}, codes.FailedPrecondition)
	if err := os.Rename(target, target+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	remoteEdit(t, m, ctx, rev, choose, codes.FailedPrecondition)
	if m.current().Inbox.Folder != m.cfg.Folder {
		t.Fatal("replaced directory accepted")
	}
	choose.ID = folderRead(t, m, ctx, rev, target, "", codes.OK).SelectToken
	rev = remoteEdit(t, m, ctx, rev, choose, codes.OK).Revision
	page = folderRead(t, m, ctx, rev, target, "", codes.OK)
	if err := os.WriteFile(target+"/taken", []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	create := &dm.PeerEdit{Kind: "mkdir", ID: page.CreateToken, Value: target + "/taken"}
	remoteEdit(t, m, ctx, rev, create, codes.FailedPrecondition)
	if data, err := os.ReadFile(create.Value); err != nil || string(data) != "unchanged" {
		t.Fatal("existing item changed")
	}
	create.Value = target + "/new"
	changed := remoteEdit(t, m, other, rev, &dm.PeerEdit{Kind: "mode", Value: "manual"}, codes.OK)
	remoteEdit(t, m, ctx, rev, create, codes.Aborted)
	remoteEdit(t, m, ctx, changed.Revision, create, codes.FailedPrecondition)
	if _, err := os.Stat(create.Value); !os.IsNotExist(err) {
		t.Fatal("stale review created a folder")
	}
	rev = changed.Revision
	create.ID = folderRead(t, m, ctx, rev, target, "", codes.OK).CreateToken
	applied := remoteEdit(t, m, ctx, rev, create, codes.OK)
	loc := m.current().Inbox
	if loc.Folder != create.Value || loc.Volume == (diskID{}) || applied.InboxPath != create.Value {
		t.Fatal("inbox not pinned")
	}
	m.Close()
	restarted := openTest(t, m.cfg)
	remoteEdit(t, restarted, ctx, applied.Revision, choose, codes.Aborted)
	if restarted.current().Inbox != loc || restarted.current().Mode != "manual" {
		t.Fatal("restart forgot the selected folder or mode")
	}
}

func TestYOLOOnlySettings(t *testing.T) {
	m, ctx, id := adminFixture(t)
	localAdmin(t, m, dm.AdminRequest{Action: "grant", Grant: dm.AdminGrant{Device: id, Mode: true}})
	view := remoteEdit(t, m, ctx, "", nil, codes.OK)
	if view.Yolo || view.InboxPath != "" || view.Folder != nil {
		t.Fatal("ordinary grant disclosed a path")
	}
	folderRead(t, m, ctx, view.Revision, "", "", codes.PermissionDenied)
	remoteEdit(t, m, ctx, view.Revision, &dm.PeerEdit{Kind: "folder", ID: view.Revision, Value: "/Users/Example/Downloads"}, codes.PermissionDenied)
	r := dm.SettingsRequest{Peer: id, Revision: view.Revision, Browse: &dm.FolderQuery{Path: "/demo"}}
	for _, name := range []string{"", "..", "sibling/name", "bad\nname", ".hidden", "a\u202eb", "LIbrary", "Sample.APP", "LaunchAgents", strings.Repeat("a", 256)} {
		if readFolderPage(r.Browse, &pb.PeerFolderPage{Path: "/demo", Entries: []string{name}}) != nil {
			t.Fatal("unsafe folder accepted")
		}
	}
	if _, err := m.PeerSettings(t.Context(), r); err == nil || !strings.Contains(err.Error(), "YOLO") {
		t.Fatal("ordinary peer attempted to send a folder path")
	}
	r.Edit = &dm.PeerEdit{Kind: "mode", Value: "manual"}
	if _, err := settingsWireRequest(r); err == nil {
		t.Fatal("combined browse and write")
	}
}
