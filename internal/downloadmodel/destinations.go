package downloadmodel

import "context"

// Choice is an opaque directory reference. Only the receiver translates it
// into a path. Label is presentation data, never authority to write.
type Choice struct {
	ID       string `json:"id"`
	Revision uint64 `json:"revision"`
	Label    string `json:"label,omitempty"`
}

type ExistingJob struct{ ID string }

func (e ExistingJob) Error() string { return "Already active · unchanged destinations · " + e.ID }

// DestinationRequest belongs to the same-user control socket. When Peer is
// set, "list" reads receiver-approved labels. "remember" and "reset"
// change only the initiating device's preferences.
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
	Managed    bool     `json:"managed,omitempty"`
	AllOrigins bool     `json:"all_origins,omitempty"`
	ID         string   `json:"id,omitempty"`
	Label      string   `json:"label"`
	Path       string   `json:"path,omitempty"`
	Revision   uint64   `json:"revision,omitempty"`
	Senders    []string `json:"senders,omitempty"`
	ShowPath   bool     `json:"show_path,omitempty"`
	Available  bool     `json:"available"`
	Issue      string   `json:"issue,omitempty"`
}

type DestinationBook struct {
	Preferences map[string]Choice `json:"preferences,omitempty"`
	Device      Peer              `json:"device"`
	Default     Destination       `json:"default"`
	Entries     []Destination     `json:"entries"`
	Private     bool              `json:"local_only,omitempty"`
}

type DestinationHost interface {
	Destinations(context.Context, DestinationRequest) (DestinationBook, error)
}
