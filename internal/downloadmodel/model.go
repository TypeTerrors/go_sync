// Package downloadmodel defines the user-local API shared by the CLI, TUI and
// daemon. Peer messages have a separate schema and never carry source URLs.
package downloadmodel

import (
	"math/bits"
	"time"
)

const (
	ChunkSize        = 1 << 20
	Queued           = "queued"
	Running          = "downloading"
	Waiting          = "waiting"
	Offered          = "offered"
	NeedsFolder      = "needs folder"
	NeedsDestination = "needs destination"
	Verifying        = "verifying"
	Moving           = "moving"
	Paused           = "paused"
	Failed           = "failed"
	Canceled         = "canceled"
	Complete         = "complete"
	Removed          = "removed locally"
	Unavailable      = "unavailable"
)

type Request struct {
	// CheckZIP is local to search results that did not advertise a ZIP.
	CheckZIP bool `json:"check_zip,omitempty"`
	// Local control socket only. A setup switch may only stop the reviewed process.
	ExpectedPID int `json:"expected_pid,omitempty"`
	// ReviewedRoutes freezes the peer-specific defaults shown at review.
	// It never bypasses validation, permissions or reservation checks.
	ReviewedRoutes bool              `json:"reviewed_routes,omitempty"`
	Confirm        bool              `json:"confirm,omitempty"`
	Destinations   map[string]Choice `json:"destinations,omitempty"`
	Action         string            `json:"action"`
	ID             string            `json:"id,omitempty"`
	Source         string            `json:"source,omitempty"`
	Folder         string            `json:"folder,omitempty"`
	Peers          []string          `json:"peers,omitempty"`
}

// Map uses one bit per 1 MiB chunk. Chunks can arrive out of order.
type Map []byte

func (m Map) Has(index int) bool {
	return index >= 0 && index/8 < len(m) && m[index/8]&(1<<uint(index%8)) != 0
}

// Count returns the number of set bits in [start, end). Whole bytes are
// common when displaying a large download in a narrow terminal.
func (m Map) Count(start, end int) int {
	start, end = max(0, start), min(len(m)*8, end)
	count := 0
	for ; start < end && start%8 != 0; start++ {
		if m.Has(start) {
			count++
		}
	}
	for ; start+8 <= end; start += 8 {
		count += bits.OnesCount8(m[start/8])
	}
	for ; start < end; start++ {
		if m.Has(start) {
			count++
		}
	}
	return count
}

func (m *Map) Set(index int) {
	if n := index/8 + 1 - len(*m); n > 0 {
		*m = append(*m, make([]byte, n)...)
	}
	(*m)[index/8] |= 1 << uint(index%8)
}

func (m Map) Clear(index int) {
	if index >= 0 && index/8 < len(m) {
		m[index/8] &^= 1 << uint(index%8)
	}
}

type Peer struct {
	Role         string        `json:"role,omitempty"`
	Handoff      bool          `json:"handoff,omitempty"`
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Online       bool          `json:"online"`
	LastSeen     time.Time     `json:"last_seen"`
	Mode         string        `json:"mode,omitempty"`
	Destinations bool          `json:"destinations,omitempty"`
	Latency      time.Duration `json:"latency_ns,omitempty"`
}

type Progress struct {
	Peer
	// A complete job has all chunks verified and omits the two bitmaps.
	Destination string `json:"destination,omitempty"`
	Parent      string `json:"parent,omitempty"`
	State       string `json:"state"`
	Bytes       int64  `json:"verified_bytes"`
	Verified    Map    `json:"verified,omitempty"`
	Receiving   Map    `json:"receiving,omitempty"`
	Rate        int64  `json:"bytes_per_second"`
}

type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type Job struct {
	ReviewZIP       bool              `json:"review_zip,omitempty"`
	CanResend       bool              `json:"can_resend,omitempty"`
	Delivery        Delivery          `json:"delivery,omitzero"`
	History         bool              `json:"history,omitempty"`
	StagingFolder   string            `json:"staging_folder,omitempty"`
	MovingPublished bool              `json:"moving_published,omitempty"`
	ReceiverChoice  bool              `json:"receiver_choice,omitempty"`
	Destinations    map[string]Choice `json:"destinations,omitempty"`
	Targets         []string          `json:"targets,omitempty"`
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Origin          string            `json:"origin"`
	Kind            string            `json:"kind"`
	// A summary has only the local progress totals used in the job list.
	Summary bool `json:"summary,omitempty"`
	// Total is -1 until an unknown-length source reaches EOF.
	Total      int64      `json:"total"`
	Path       string     `json:"path,omitempty"`
	State      string     `json:"state"`
	Error      string     `json:"error,omitempty"`
	Digest     string     `json:"sha256,omitempty"`
	Created    time.Time  `json:"created"`
	Progress   []Progress `json:"progress"`
	Files      []File     `json:"files,omitempty"`
	InfoHash   string     `json:"info_hash,omitempty"`
	Folder     string     `json:"folder,omitempty"`
	SwarmPeers int        `json:"swarm_peers,omitempty"`
	SwarmBytes int64      `json:"swarm_bytes,omitempty"`
}

func (j Job) Device(id string) Progress {
	for _, p := range j.Progress {
		if p.ID == id {
			return p
		}
	}
	return Progress{}
}

type Snapshot struct {
	Role        string            `json:"role,omitempty"`
	Terminals   int               `json:"terminals,omitempty"`
	LAN         string            `json:"lan,omitempty"`
	Preferences map[string]Choice `json:"preferences,omitempty"`
	Device      Peer              `json:"device"`
	Peers       []Peer            `json:"peers"`
	Jobs        []Job             `json:"jobs"`
	Down        int64             `json:"down_bytes_per_second"`
	Up          int64             `json:"up_bytes_per_second"`
	Folder      string            `json:"folder,omitempty"`
}
