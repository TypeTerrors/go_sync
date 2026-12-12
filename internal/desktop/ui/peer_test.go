//go:build desktop && (linux || darwin)

package ui

import (
	"github.com/TypeTerrors/go_sync/internal/configfile"
	"github.com/TypeTerrors/go_sync/internal/control"
	"github.com/TypeTerrors/go_sync/internal/desktop/status"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"strings"
	"testing"
	"time"
)

func TestActivityKeepsDuplicateNamesAndStableLinks(t *testing.T) {
	a, b := strings.Repeat("a", 32), strings.Repeat("c", 32)
	host := control.Activity{PID: 42, Updated: time.Now(), Downloads: dm.Activity{
		Peers: []dm.Peer{{Name: "Twin", ID: a}, {Name: "Twin", ID: b}},
		Jobs:  []dm.ActivityJob{{Name: "Coastline.bin", ID: a, State: dm.Offered}, {Name: "Coastline.bin", ID: b, State: dm.Complete}}}}
	model := (status.Model{}).WithPeer(host, time.Now())
	window := windowData("/studio", configfile.Description{}, model, status.Service{}, time.Now())
	peers := window["peerRows"].([]map[string]string)
	jobs := window["transferRows"].([]map[string]string)
	issues := window["issueRows"].([]map[string]string)
	if len(peers) != 2 || len(jobs) != 2 || len(issues) != 1 || peers[0]["id"] == peers[1]["id"] || jobs[0]["id"] == jobs[1]["id"] {
		t.Fatal(window)
	}
	if id, ok := downloadLink(issues[0]["action"]); !ok || id != a {
		t.Fatal(issues)
	}
	for _, s := range []string{"download:../../escape", "download:" + b + "/", "download:--argument", "download:" + strings.Repeat("g", 32)} {
		if _, ok := downloadLink(s); ok {
			t.Fatal(s)
		}
	}
}
