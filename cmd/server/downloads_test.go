//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/conf"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/downloads"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/TypeTerrors/go_sync/internal/sessions"
	"github.com/TypeTerrors/go_sync/internal/testfs"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type downloadNode struct {
	*downloads.Manager
	folders   *sessions.Manager
	addr, id  string
	wantInbox string
	cfg       conf.Config
	close     func()
}

func TestDownloadProfileSetup(t *testing.T) {
	root := t.TempDir()
	from, to := filepath.Join(root, "from"), filepath.Join(root, "to")
	invite := filepath.Join(root, "invite")
	for _, flags := range [][]string{
		{"--port", "-1"}, {"--receive-mode", "on"}, {"--fanout", "33"},
		{"--peers", "mac.local"}, {"--peers", "[::1]:999999"}, {"--peers", "mac.local:9876,"},
	} {
		for _, command := range []string{"start", "host"} {
			if _, err := parseDownloadOptions(append([]string{command, "--profile", from}, flags...)); err == nil {
				t.Fatalf("accepted %s %v", command, flags)
			}
		}
	}
	issue := []string{"invite", "--profile", from, "--name", "Studio", "--out", invite}
	if err := downloadsCommand(issue); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(invite, "ca-key.pem")); !os.IsNotExist(err) {
		t.Fatal("invitation includes the authority key")
	}
	join := []string{"join", "--profile", to, "--identity", invite}
	if err := downloadsCommand(join); err != nil {
		t.Fatal(err)
	}
	if err := downloadsCommand(join); err == nil {
		t.Fatal("replaced an existing identity")
	}
	issue[2] = to
	if err := downloadsCommand(issue); err == nil || !strings.Contains(err.Error(), "started this group") {
		t.Fatalf("unexpected invitation result on receiver: %v", err)
	}
}

func authority(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "authority")
	if err := createAuthority(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Each node uses a real TCP listener, device certificate, private state,
// transfer budget and destination. No mDNS or upstream swarms in unit tests.
func startNode(t *testing.T, ca, name, mode string, peers ...*downloadNode) *downloadNode {
	t.Helper()
	return startWithFanout(t, ca, name, mode, 2, peers...)
}

func startWithFanout(t *testing.T, ca, name, mode string, fanout int, peers ...*downloadNode) *downloadNode {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "profile", "identity")
	if err := issuePeer(ca, dir, name, 1); err != nil {
		t.Fatal(err)
	}
	n := &downloadNode{cfg: conf.Config{
		TLSCA: filepath.Join(dir, "ca.pem"), TLSCert: filepath.Join(dir, "peer.pem"), TLSKey: filepath.Join(dir, "peer-key.pem"),
		StateDir: filepath.Join(root, "profile", "state"), ReceiveFolder: filepath.Join(root, "inbox"), ReceiveMode: mode, Fanout: fanout,
	}}
	// The inbox itself must not exist until the first transfer.
	n.wantInbox = filepath.Join(testfs.RealDir(t, root), "inbox")
	var addresses []string
	for _, peer := range peers {
		addresses = append(addresses, peer.addr)
	}
	n.cfg.Peers = strings.Join(addresses, ",")
	n.serve(t, name)
	return n
}

func (n *downloadNode) serve(t *testing.T, name string) {
	t.Helper()
	serverCreds, clientCreds, err := transport(n.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if n.addr == "" {
		n.addr = "127.0.0.1:0"
	}
	l, err := net.Listen("tcp", n.addr)
	if err != nil {
		t.Fatal(err)
	}
	n.addr = l.Addr().String()
	port := l.Addr().(*net.TCPAddr).Port
	ctx, cancel := context.WithCancel(t.Context())
	budget, err := servers.NewTransferBudget(2, 0, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	session, err := sessions.New(ctx, sessions.Config{StateDir: filepath.Join(n.cfg.StateDir, "sessions"), Port: port, Name: name, ReceiveMode: n.cfg.ReceiveMode, ReceiveFolder: n.cfg.ReceiveFolder, Budget: budget})
	if err != nil {
		t.Fatal(err)
	}
	m, err := openDownloads(ctx, n.cfg, session, nil, port, clientCreds, budget, downloadHost, nil)
	if err != nil {
		t.Fatal(err)
	}
	n.Manager = m
	n.folders = session
	n.id = m.Snapshot().Device.ID
	server := grpc.NewServer(grpc.Creds(serverCreds), grpc.WaitForHandlers(true))
	m.Register(server)
	session.Register(server)
	go func() { _ = server.Serve(l) }()
	n.close = sync.OnceFunc(func() { cancel(); server.Stop(); m.Close(); _ = session.Close() })
	t.Cleanup(n.close)
}

func (n *downloadNode) submit(t *testing.T, input string, ids ...string) string {
	t.Helper()
	id, err := n.Action(t.Context(), dm.Request{Action: "add", Source: input, Peers: ids})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (n *downloadNode) job(id string) dm.Job {
	for _, j := range n.Snapshot().Jobs {
		if j.ID == id {
			return j
		}
	}
	return dm.Job{}
}

func (n *downloadNode) wait(t *testing.T, id string, predicate func(dm.Job) bool) dm.Job {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		j := n.job(id)
		if predicate(j) {
			return j
		}
		if j.State == dm.Failed || time.Now().After(deadline) {
			t.Fatalf("%s: job %s did not converge: %+v", n.id, id, j)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (n *downloadNode) check(t *testing.T, id string, data []byte) dm.Job {
	t.Helper()
	j := n.wait(t, id, func(j dm.Job) bool { return j.State == dm.Complete })
	got, err := os.ReadFile(j.Path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("%s output mismatch: %v", j.Path, err)
	}
	sum := sha256.Sum256(data)
	if j.Digest != hex.EncodeToString(sum[:]) {
		t.Fatal("incorrect SHA-256")
	}
	return j
}

func TestMirroringThroughRelayBeforeEOF(t *testing.T) {
	ca := authority(t)
	a := startNode(t, ca, "Mac", "automatic")
	b := startNode(t, ca, "Studio", "automatic", a)
	c := startNode(t, ca, "Mini", "automatic", b)
	data := bytes.Repeat([]byte("ocean"), 750001)
	parent := t
	for i, pair := range [][2]*downloadNode{{a, c}, {c, a}} {
		t.Run(fmt.Sprintf("origin-%d", i), func(t *testing.T) {
			origin, leaf := pair[0], pair[1]
			var upstream atomic.Int32
			finish := make(chan struct{})
			release := sync.OnceFunc(func() { close(finish) })
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				upstream.Add(1)
				if i == 0 {
					w.Header().Set("Content-Length", fmt.Sprint(len(data)))
				}
				_, _ = w.Write(data[:2*dm.ChunkSize])
				w.(http.Flusher).Flush()
				select {
				case <-finish:
				case <-r.Context().Done():
					return
				}
				_, _ = w.Write(data[2*dm.ChunkSize:])
			}))
			defer srv.Close()
			defer release()
			id := origin.submit(t, srv.URL+"/大海.bin?token=private-token")
			j := origin.wait(t, id, func(j dm.Job) bool { return j.Device(leaf.id).Bytes >= 2*dm.ChunkSize })
			if j.Device(leaf.id).Parent != b.id || j.Device(b.id).Parent != origin.id || j.State == dm.Complete {
				t.Fatalf("incorrect relay tree: %+v", j)
			}
			if i == 1 && j.Total != -1 {
				t.Fatal("unknown length not preserved")
			}
			if len(origin.Snapshot().Peers) != 1 || len(leaf.Snapshot().Peers) != 1 {
				t.Fatal("endpoints made direct contact")
			}
			if i == 0 {
				// Drop and restart the only relay with staged chunks on disk.
				b.close()
				b.serve(parent, "Studio")
			}
			release()
			for _, n := range []*downloadNode{origin, b, leaf} {
				n.check(t, id, data)
				if n != origin {
					record, err := os.ReadFile(filepath.Join(n.cfg.StateDir, "downloads", id+".json"))
					if err != nil || bytes.Contains(record, []byte("private-token")) {
						t.Fatalf("source was not kept private: %v", err)
					}
				}
			}
			if upstream.Load() != 1 {
				t.Fatalf("%d upstream requests", upstream.Load())
			}
		})
	}
}

// Connections are permitted by CA membership. Per-job selection must also
// hold on independent Describe and ReadChunk RPCs, including at a relay.
func TestDownloadPolicyAndPrivateGroup(t *testing.T) {
	ca := authority(t)
	a := startNode(t, ca, "Mac", "automatic")
	manual := startNode(t, ca, "Desk", "manual", a)
	extra := startNode(t, ca, "Tablet", "automatic", a, manual)
	off := startNode(t, ca, "Vault", "off", a)
	stranger := startNode(t, authority(t), "Visitor", "automatic", a)
	data := bytes.Repeat([]byte("project"), 150001)
	file := filepath.Join(t.TempDir(), "project.zip")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	id := a.submit(t, file, manual.id)
	offered := manual.wait(t, id, func(j dm.Job) bool { return j.State == dm.Offered })
	if offered.Device(manual.id).Bytes != 0 {
		t.Fatal("manual copied before accepting")
	}
	a.wait(t, id, func(j dm.Job) bool { return j.Device(manual.id).State == dm.Offered })
	if _, err := manual.Action(t.Context(), dm.Request{Action: "accept", ID: id, Folder: manual.cfg.StateDir}); err == nil || manual.job(id).State != dm.Offered {
		t.Fatal("invalid location accepted the offer")
	}
	chosen := t.TempDir()
	if _, err := manual.Action(t.Context(), dm.Request{Action: "accept", ID: id, Folder: chosen}); err != nil {
		t.Fatal(err)
	}
	got := manual.check(t, id, data)
	if got.Path != filepath.Join(testfs.RealDir(t, chosen), "project.zip") {
		t.Fatal("manual choice ignored", got.Path)
	}
	client := func(n *downloadNode, creds credentials.TransportCredentials) pb.DownloadServiceClient {
		conn, err := grpc.NewClient(n.addr, grpc.WithTransportCredentials(creds))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return pb.NewDownloadServiceClient(conn)
	}
	_, creds, err := transport(extra.cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []*downloadNode{a, manual} {
		rpc := client(n, creds)
		ref := &pb.DownloadRef{Job: id, Generation: 1}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		if _, err := rpc.Describe(ctx, ref); err == nil {
			t.Error("disclosed restricted manifest")
		}
		if _, err := rpc.ReadChunk(ctx, ref); err == nil {
			t.Error("disclosed restricted content")
		}
		cancel()
	}
	public := a.submit(t, file)
	extra.check(t, public, data)
	if extra.job(id).ID != "" || off.job(public).ID != "" || stranger.job(public).ID != "" {
		t.Fatal("policy ignored")
	}
	peers := a.Snapshot().Peers
	if slices.ContainsFunc(peers, func(d dm.Peer) bool { return d.ID == stranger.id }) {
		t.Fatal("mismatched authority admitted")
	}
	if _, err := manual.Action(t.Context(), dm.Request{Action: "forget", ID: id}); err != nil {
		t.Fatal(err)
	}
	manual.close()
	manual.serve(t, "Desk")
	manual.wait(t, public, func(j dm.Job) bool { return j.State == dm.Offered })
	// The original job is still advertised by A after this device restarts.
	next := a.submit(t, file, manual.id)
	manual.wait(t, next, func(j dm.Job) bool { return j.State == dm.Offered })
	if _, err := manual.Action(t.Context(), dm.Request{Action: "cancel", ID: next}); err != nil {
		t.Fatal(err)
	}
	a.wait(t, next, func(j dm.Job) bool { return j.Device(manual.id).State == dm.Canceled })
	if manual.job(id).ID != "" {
		t.Error("forgotten job re-imported")
	}
	if b, err := os.ReadFile(got.Path); err != nil || !bytes.Equal(data, b) {
		t.Error("forget modified published file")
	}
}

func TestDownloadRetriesFromIntactHolder(t *testing.T) {
	ca := authority(t)
	origin := startNode(t, ca, "Source", "automatic")
	replica := startNode(t, ca, "Replica", "automatic", origin)
	original := []byte("exact content")
	name := filepath.Join(t.TempDir(), "note")
	if err := os.WriteFile(name, original, 0600); err != nil {
		t.Fatal(err)
	}
	id := origin.submit(t, name)
	source := origin.check(t, id, original)
	replica.check(t, id, original)
	if err := os.WriteFile(source.Path, []byte("local changes"), 0600); err != nil {
		t.Fatal(err)
	}
	leaf := startNode(t, ca, "Leaf", "automatic", origin, replica)
	out := leaf.check(t, id, original)
	if out.Device(leaf.id).Parent != replica.id {
		t.Fatal("copied changed data from the origin")
	}
	if b, err := os.ReadFile(source.Path); err != nil || string(b) != "local changes" {
		t.Error("overwrote local changes")
	}
}

// The two tools use different identifiers. A single configured address
// should make both direct peers available without inferring a relay address.
func TestOneManualAddressPopulatesBothTools(t *testing.T) {
	ca := authority(t)
	a := startNode(t, ca, "Atlas", "automatic")
	b := startNode(t, ca, "Studio", "manual", a)
	c := startNode(t, ca, "Mini", "automatic", b)
	for _, pair := range [][2]*downloadNode{{a, b}, {b, a}, {b, c}, {c, b}} {
		local, remote := pair[0], pair[1]
		device := remote.folders.Snapshot().Device
		matched := false
		for end := time.Now().Add(7 * time.Second); time.Now().Before(end) && !matched; {
			for _, p := range local.folders.Snapshot().Peers {
				if p.ID == device.ID {
					if p.ID == remote.id || p.Address != remote.addr || p.Name != device.Name || p.ReceiveMode != device.ReceiveMode || !p.Compatible {
						t.Fatalf("incorrect folder device: %+v", p)
					}
					matched = true
				}
			}
			if !matched {
				time.Sleep(20 * time.Millisecond)
			}
		}
		if !matched {
			t.Fatalf("missing folder peer %s at %s", device.Name, local.addr)
		}
	}
	if len(a.folders.Snapshot().Peers) != 1 || len(c.folders.Snapshot().Peers) != 1 {
		t.Fatal("relayed devices must not be offered as a direct folder destination")
	}
}
