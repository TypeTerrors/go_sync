package downloads

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

func TestOpenLANOnlyAdvertisesLiveOrParticipatingCopies(t *testing.T) {
	source, receiver, stranger := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	m := &Manager{cfg: Config{StateDir: t.TempDir(), LAN: &autolan.Network{}}}
	h := manifest{Origin: source, LAN: &autolan.Origin{Mode: "open"}}
	j := m.newJob(record{Header: h, Signature: []byte{1}, Created: time.Now().Add(-time.Hour), State: dm.Running})
	if j.listing(receiver, nil, nil) == nil || !j.rec.participant(receiver) {
		t.Fatal("did not admit live subscriber")
	}
	var saved record
	b, err := os.ReadFile(j.recordPath())
	if err != nil || json.Unmarshal(b, &saved) != nil || !slices.Equal(saved.OpenPeers, []string{receiver}) {
		t.Fatalf("participant did not survive persistence: %v", err)
	}
	j.rec.State = dm.Complete
	if j.listing(receiver, nil, nil) == nil || j.listing(stranger, nil, nil) != nil || j.rec.participant(stranger) {
		t.Fatal("completed history exposed or returning receiver excluded")
	}
	j.rec.Created = time.Now()
	if j.listing(stranger, nil, nil) == nil {
		t.Fatal("discovery race dropped a small download")
	}
	j.rec.Header.LAN.Mode = "named"
	if j.listing(receiver, nil, nil) != nil {
		t.Fatal("named job exposed to public network")
	}
	j.rec.Header.LAN = nil
	if j.listing(receiver, nil, nil) != nil {
		t.Fatal("invitation-only job exposed to public network")
	}
	j.rec.Header.LAN = &autolan.Origin{Mode: "open"}
	j.rec.Private = true
	if j.listing(receiver, nil, nil) != nil {
		t.Fatal("local job exposed")
	}
}
