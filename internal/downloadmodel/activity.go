package downloadmodel

// Activity is the bounded summary shared by the tray and peer controls. No
// search input, source URL, filesystem path, file list or bitmaps go in a row.
type Activity struct {
	Device    Peer          `json:"device"`
	Peers     []Peer        `json:"peers,omitempty"`
	Jobs      []ActivityJob `json:"jobs,omitempty"`
	Down      int64         `json:"down_bytes_per_second"`
	Up        int64         `json:"up_bytes_per_second"`
	Folder    string        `json:"folder,omitempty"`
	Active    int           `json:"active"`
	Mirroring int           `json:"mirroring"`
	Attention int           `json:"attention"`
}

type ActivityJob struct {
	Delivery  Delivery `json:"delivery,omitzero"`
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	State     string   `json:"state"`
	Origin    string   `json:"origin"`
	Total     int64    `json:"total"`
	Bytes     int64    `json:"verified_bytes"`
	Copies    int      `json:"copies,omitempty"`
	Ready     int      `json:"ready,omitempty"`
	Offline   int      `json:"offline,omitempty"`
	Pending   int      `json:"pending,omitempty"`
	Mirroring int      `json:"mirroring,omitempty"`
}

func Active(state string) bool {
	switch state {
	case Queued, Running, Waiting, Verifying, Moving:
		return true
	}
	return false
}

func NeedsAttention(state string) bool {
	return state == Offered || state == Failed || state == NeedsFolder || state == NeedsDestination
}
