// Package sessionmodel defines the local control contract without importing the
// synchronization engine. Desktop and terminal clients only consume these DTOs.
package sessionmodel

import (
	"context"
	"github.com/TypeTerrors/go_sync/internal/telemetry"
	"time"
)

const Protocol = 1

type Peer struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Address       string    `json:"address"`
	LastSeen      time.Time `json:"last_seen"`
	Compatible    bool      `json:"compatible"`
	ReceiveMode   string    `json:"receive_mode,omitempty"`
	ReceiveFolder string    `json:"receive_folder,omitempty"`
	ReceiveError  string    `json:"receive_error,omitempty"`
}

type Participant struct {
	Peer        Peer   `json:"peer"`
	State       string `json:"state"`
	Destination string `json:"destination,omitempty"`
	Error       string `json:"error,omitempty"`
	Receipt     string `json:"receipt,omitempty"`
}

type Session struct {
	ID           string        `json:"id"`
	Label        string        `json:"label"`
	Role         string        `json:"role"`
	Folder       string        `json:"folder"`
	State        string        `json:"state"`
	Error        string        `json:"error,omitempty"`
	Source       Peer          `json:"source"`
	Participants []Participant `json:"participants"`
	Created      time.Time     `json:"created"`
	Updated      time.Time     `json:"updated"`
	FinalDigest  string        `json:"final_digest,omitempty"`
	FinishEpoch  uint64        `json:"finish_epoch"`
	Files        int           `json:"files"`
	Bytes        int64         `json:"bytes"`
	// MetricsGeneration changes whenever this session opens a fresh engine.
	// Counters reset independently of the daemon PID or durable session ID.
	MetricsGeneration string            `json:"metrics_generation"`
	Metrics           telemetry.Metrics `json:"metrics"`
}

type Snapshot struct {
	Receiving *ReceivingConfig `json:"receiving,omitempty"`
	Permanent *PermanentStatus `json:"permanent,omitempty"`
	Protocol  int              `json:"protocol"`
	PID       int              `json:"pid"`
	Device    Peer             `json:"device"`
	Updated   time.Time        `json:"updated"`
	Peers     []Peer           `json:"peers"`
	Sessions  []Session        `json:"sessions"`
	Insecure  bool             `json:"insecure"`
}

// ReceivingConfig is local-only configuration. Peer.ReceiveFolder contains
// only the inbox label, never this private absolute filesystem path.
type ReceivingConfig struct {
	Mode   string `json:"mode"`
	Folder string `json:"folder,omitempty"`
	Error  string `json:"error,omitempty"`
}

type PermanentStatus struct {
	Configured bool `json:"configured"`
	Running    bool `json:"running"`
}

type CreateRequest struct {
	Folder string   `json:"folder"`
	Label  string   `json:"label"`
	Peers  []string `json:"peers"`
}

// Controller is shared by the local IPC adapter, CLI and terminal interface.
// Peer RPCs do not expose these local folder-selection methods.
type Controller interface {
	Snapshot() Snapshot
	Create(context.Context, CreateRequest) (Session, error)
	Accept(context.Context, string, string) (Session, error)
	Finish(context.Context, string) error
	Cancel(context.Context, string) error
	Resume(context.Context, string) error
	AddPeer(context.Context, string) (Peer, error)
}
