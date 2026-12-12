package downloadmodel

import "context"

// DestinationRequest belongs to the same-user control socket. When Peer is
// set, only "list" is allowed and only receiver-approved labels are returned.
type DestinationRequest struct {
	Action   string   `json:"action"`
	Peer     string   `json:"peer,omitempty"`
	ID       string   `json:"id,omitempty"`
	Label    string   `json:"label,omitempty"`
	Path     string   `json:"path,omitempty"`
	Mode     string   `json:"mode,omitempty"`
	Senders  []string `json:"senders,omitempty"`
	ShowPath bool     `json:"show_path,omitempty"`
	Revision uint64   `json:"revision,omitempty"`
}

type Destination struct {
	ID        string   `json:"id,omitempty"`
	Label     string   `json:"label"`
	Path      string   `json:"path,omitempty"`
	Revision  uint64   `json:"revision,omitempty"`
	Senders   []string `json:"senders,omitempty"`
	ShowPath  bool     `json:"show_path,omitempty"`
	Available bool     `json:"available"`
	Issue     string   `json:"issue,omitempty"`
}

type DestinationBook struct {
	Device  Peer          `json:"device"`
	Default Destination   `json:"default"`
	Entries []Destination `json:"entries"`
	Private bool          `json:"local_only,omitempty"`
}

type DestinationHost interface {
	Destinations(context.Context, DestinationRequest) (DestinationBook, error)
}
