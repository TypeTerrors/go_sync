package downloads

import (
	"net"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/time/rate"
)

type albumSeeder struct {
	hash metainfo.Hash
	addr krpc.NodeAddr
}

func (s albumSeeder) AddPeer(metainfo.Hash, krpc.NodeAddr) {}
func (s albumSeeder) GetPeers(h metainfo.Hash) []krpc.NodeAddr {
	if h == s.hash {
		return []krpc.NodeAddr{s.addr}
	}
	return nil
}

// Exercise the same path as a pasted hash, without a tracker, display name,
// explicit peer or a connection to the public DHT. The fixture seeder is
// discoverable only by asking the local bootstrap node for this info hash.
func TestBareHashDiscoversMetadata(t *testing.T) {
	link, files, total := seedAlbum(t, false)
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := net.ResolveTCPAddr("tcp4", u.Query().Get("x.pe"))
	if err != nil {
		t.Fatal(err)
	}
	hash := catalog.InfoHash(link)
	var id metainfo.Hash
	if err := id.FromHexString(hash); err != nil {
		t.Fatal(err)
	}
	peers := albumSeeder{id, krpc.NodeAddr{IP: seed.IP.To4(), Port: seed.Port}}
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var lookups atomic.Int32
	cfg := dht.NewDefaultServerConfig()
	cfg.Conn, cfg.PeerStore = conn, peers
	// The fixture and the client share a process. Give the fixture its
	// own reply budget so a burst of client lookups cannot starve replies.
	cfg.SendLimiter = rate.NewLimiter(25, 25)
	cfg.StartingNodes = nil
	cfg.OnQuery = func(q *krpc.Msg, _ net.Addr) bool {
		if q.Q == "get_peers" {
			lookups.Add(1)
		}
		return true
	}
	node, err := dht.NewServer(cfg)
	if err != nil {
		conn.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { node.Close() })
	original := dht.DefaultGlobalBootstrapHostPorts
	defer func() {
		if t.Failed() {
			t.Logf("local DHT received %d lookups", lookups.Load())
		}
	}()
	dht.DefaultGlobalBootstrapHostPorts = []string{conn.LocalAddr().String()}
	t.Cleanup(func() { dht.DefaultGlobalBootstrapHostPorts = original })

	opts := testConfig(t)
	opts.NoDHT = false
	m := openTest(t, opts)
	j := waitJob(t, m, addTest(t, m, hash), finished)
	if lookups.Load() == 0 || j.InfoHash != hash || j.Name != "Album" || j.Total != total || len(j.Files) != len(files) {
		t.Fatal("did not discover the complete album from a bare info hash")
	}
	for name, data := range files {
		checkFile(t, filepath.Join(j.Path, name), data)
	}
}
