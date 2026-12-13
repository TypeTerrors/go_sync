package downloadmodel

import "context"

// AdminGrant is issued only by the receiver through the local control
// socket. Every administrator may read the mode. All writes are opt-in.
type AdminGrant struct {
	Device  string       `json:"device"`
	Mode    bool         `json:"mode,omitempty"`
	Inboxes []string     `json:"inboxes,omitempty"`
	Rename  []string     `json:"rename,omitempty"`
	Access  []SenderPair `json:"access,omitempty"`
}

type SenderPair struct {
	Destination string `json:"destination"`
	Sender      string `json:"sender"`
}

// Only the local owner ever sees a path or other administrators.
type AdminRequest struct {
	Action string     `json:"action"`
	Grant  AdminGrant `json:"grant,omitempty"`
	ID     string     `json:"id,omitempty"`
	Label  string     `json:"label,omitempty"`
	Path   string     `json:"path,omitempty"`
}

type AdminBook struct {
	Receiver string        `json:"receiver"`
	Grants   []AdminGrant  `json:"grants"`
	Inboxes  []Destination `json:"inboxes"`
}

// PeerEdit changes one item. A read has no edit or revision.
type SettingsRequest struct {
	Peer     string    `json:"peer"`
	Revision string    `json:"revision,omitempty"`
	Edit     *PeerEdit `json:"edit,omitempty"`
}

type PeerEdit struct {
	Kind  string `json:"kind"` // mode, inbox, rename, allow or revoke
	ID    string `json:"id,omitempty"`
	Value string `json:"value,omitempty"`
}

type InboxOption struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Selected  bool   `json:"selected"`
	Available bool   `json:"available"`
}

type EditableDestination struct {
	ID      string             `json:"id"`
	Label   string             `json:"label"`
	Rename  bool               `json:"rename"`
	Senders []SenderPermission `json:"senders,omitempty"`
}

type SenderPermission struct {
	Device  string `json:"device"`
	Allowed bool   `json:"allowed"`
}

type PeerSettings struct {
	Receiver      string                `json:"receiver"`
	Revision      string                `json:"revision"`
	Mode          string                `json:"mode"`
	CanChangeMode bool                  `json:"can_change_mode"`
	Inboxes       []InboxOption         `json:"inboxes,omitempty"`
	Destinations  []EditableDestination `json:"destinations,omitempty"`
}

type AdminHost interface {
	Admin(context.Context, AdminRequest) (AdminBook, error)
}

type SettingsHost interface {
	PeerSettings(context.Context, SettingsRequest) (PeerSettings, error)
}
