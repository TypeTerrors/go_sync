package downloadmodel

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"
)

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

// The grant book and its paths are only available to the local owner.
type AdminRequest struct {
	Action string     `json:"action"`
	Grant  AdminGrant `json:"grant,omitempty"`
	ID     string     `json:"id,omitempty"`
	Label  string     `json:"label,omitempty"`
	Path   string     `json:"path,omitempty"`
}

type AdminBook struct {
	YOLO     bool          `json:"yolo,omitempty"`
	Receiver string        `json:"receiver"`
	Grants   []AdminGrant  `json:"grants"`
	Inboxes  []Destination `json:"inboxes"`
}

// An initial read has no revision. Browsing and editing both require the
// receiver's current revision. Only YOLO groups can exchange folder paths.
type SettingsRequest struct {
	Peer     string       `json:"peer"`
	Revision string       `json:"revision,omitempty"`
	Edit     *PeerEdit    `json:"edit,omitempty"`
	Browse   *FolderQuery `json:"browse,omitempty"`
}

type FolderQuery struct {
	Path  string `json:"path,omitempty"` // empty for the list of starting places
	After string `json:"after,omitempty"`
}

type FolderPage struct {
	Path        string   `json:"path"`
	Parent      string   `json:"parent,omitempty"`
	Entries     []string `json:"entries"` // absolute starting places, otherwise child names
	Next        string   `json:"next,omitempty"`
	FreeBytes   int64    `json:"free_bytes"`
	SelectToken string   `json:"select_token,omitempty"`
	CreateToken string   `json:"create_token,omitempty"`
}

type PeerEdit struct {
	Kind  string `json:"kind"` // mode, inbox, folder, mkdir, rename, allow or revoke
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
	YOLO          bool                  `json:"yolo,omitempty"`
	InboxPath     string                `json:"inbox_path,omitempty"`
	Folder        *FolderPage           `json:"folder,omitempty"`
	Inboxes       []InboxOption         `json:"inboxes,omitempty"`
	Destinations  []EditableDestination `json:"destinations,omitempty"`
}

type AdminHost interface {
	Admin(context.Context, AdminRequest) (AdminBook, error)
}

type SettingsHost interface {
	PeerSettings(context.Context, SettingsRequest) (PeerSettings, error)
}

// ValidFolderName defines one visible YOLO directory component. Apply the
// same exclusions to drafts, requests and replies before opening any path.
func ValidFolderName(name string) bool {
	if name == "" || len(name) > 255 || name[0] == '.' || strings.ContainsAny(name, "/\\") ||
		strings.TrimSpace(name) != name || !utf8.ValidString(name) ||
		strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return false
	}
	lower := strings.ToLower(name)
	switch lower {
	case "library", "applications", "launchagents", "launchdaemons", "bin", "sbin", "autostart":
		return false
	}
	return !strings.HasSuffix(lower, ".app")
}
