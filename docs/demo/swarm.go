//go:build ignore

// A private seeder for live UI recordings. It binds only loopback and never
// needs to be compiled into GoSync. Use swarm.sh or the isolated test LAN
// described in docs/LAN_TESTING.md.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/time/rate"
)

type localPeer struct {
	hash    metainfo.Hash
	peer    krpc.NodeAddr
	enabled chan struct{}
	queries atomic.Int32
}

func (p *localPeer) AddPeer(metainfo.Hash, krpc.NodeAddr) {}
func (p *localPeer) GetPeers(hash metainfo.Hash) []krpc.NodeAddr {
	if hash == p.hash {
		p.queries.Add(1)
		// Wait briefly for the presentation harness to inspect the
		// pending metadata state before replying to the first lookup.
		select {
		case <-p.enabled:
			return []krpc.NodeAddr{p.peer}
		case <-time.After(2 * time.Second):
		}
	}
	return nil
}
func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	if os.Getenv("GOSYNC_PRIVATE_LAN") != "1" {
		panic("use docs/demo/isolated.sh")
	}
	root, err := os.MkdirTemp("", "gosync-demo-seed-")
	check(err)
	defer os.RemoveAll(root)
	album := filepath.Join(root, "Field Recordings")
	limit := rate.Limit(2 << 20)
	if len(os.Args) == 2 && os.Args[1] == "--test-zip" {
		album = filepath.Join(root, "Samples.zip")
		file, err := os.Create(album)
		check(err)
		z := zip.NewWriter(file)
		w, err := z.Create("readme.txt")
		check(err)
		_, err = w.Write([]byte("Synthetic GoSync fixture"))
		check(err)
		check(z.Close())
		check(file.Close())
	} else if len(os.Args) >= 2 && os.Args[1] == "--test-video" {
		// The private Plex fixture supplies a generated pattern, never a
		// user library. A native origin uses a private temporary directory.
		dir := "/fixture"
		if len(os.Args) == 3 {
			dir = os.Args[2]
		}
		name := os.Getenv("GOSYNC_TEST_NAME")
		if !filepath.IsAbs(dir) || len(os.Args) > 3 || filepath.Base(name) != name || filepath.Ext(name) != ".mp4" {
			panic("expected a generated file under the private fixture directory")
		}
		video, err := os.ReadFile(filepath.Join(dir, name))
		check(err)
		album = filepath.Join(root, name)
		check(os.WriteFile(album, video, 0600))
		limit = 256 << 10
	} else {
		for i := 1; i <= 30; i++ {
			dir := filepath.Join(album, fmt.Sprintf("Day %02d", (i-1)/6+1))
			check(os.MkdirAll(dir, 0700))
			name := fmt.Sprintf("Track %02d.raw", i)
			check(os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte{byte(i)}, (216+i)*1024), 0600))
		}
	}
	info := metainfo.Info{PieceLength: 256 << 10}
	check(info.BuildFromFilePath(album))
	raw, err := bencode.Marshal(info)
	check(err)
	mi := metainfo.MetaInfo{InfoBytes: raw}
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = root
	cfg.ListenHost = func(string) string { return "127.0.0.1" }
	cfg.ListenPort = 0
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.DisableIPv6 = true
	cfg.DisableUTP = true
	cfg.NoDefaultPortForwarding = true
	cfg.Seed = true
	cfg.UploadRateLimiter = rate.NewLimiter(limit, 256<<10)
	client, err := torrent.NewClient(cfg)
	check(err)
	defer client.Close()
	t, err := client.AddTorrent(&mi)
	check(err)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	check(t.VerifyDataContext(ctx))
	if t.BytesCompleted() != info.TotalLength() {
		panic("incomplete fixture")
	}
	addr, err := net.ResolveTCPAddr("tcp4", client.ListenAddrs()[0].String())
	check(err)
	store := &localPeer{enabled: make(chan struct{}), hash: mi.HashInfoBytes(), peer: krpc.NodeAddr{IP: addr.IP.To4(), Port: addr.Port}}
	ports := map[string]bool{}
	for _, hp := range dht.DefaultGlobalBootstrapHostPorts {
		host, port, err := net.SplitHostPort(hp)
		check(err)
		ips, err := net.LookupIP(host)
		check(err)
		for _, ip := range ips {
			if !ip.IsLoopback() {
				panic("private LAN required")
			}
		}
		if ports[port] {
			continue
		}
		ports[port] = true
		conn, err := net.ListenPacket("udp4", "127.0.0.1:"+port)
		check(err)
		c := dht.NewDefaultServerConfig()
		c.Conn, c.PeerStore = conn, store
		c.SendLimiter = rate.NewLimiter(40, 40)
		c.StartingNodes = nil
		n, err := dht.NewServer(c)
		check(err)
		defer n.Close()
	}
	check(json.NewEncoder(os.Stdout).Encode(map[string]any{"hash": store.hash.HexString(), "bytes": info.TotalLength(), "path": album}))
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		switch scan.Text() {
		case "serve":
			close(store.enabled)
		case "queries":
		case "sent":
			stats := t.Stats()
			fmt.Println(stats.BytesWrittenData.Int64())
			continue
		case "finish":
			cfg.UploadRateLimiter.SetLimit(2 << 20)
		default:
			return
		}
		fmt.Println(store.queries.Load())
	}
}
