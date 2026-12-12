// Package sessions manages temporary one-way folder transfers inside a daemon.
// UI clients never own the lifetime of a transfer.
package sessions

import (
	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/TypeTerrors/go_sync/internal/sessionmodel"
	"google.golang.org/grpc"
	"time"
)

const Protocol = sessionmodel.Protocol

type Config struct {
	SuspendReceivers bool
	StateDir         string
	Name             string
	ReceiveMode      string
	ReceiveFolder    string
	Port             int
	Interval         time.Duration
	DialOptions      []grpc.DialOption
	// ReservedRoots includes permanent folders managed by this daemon.
	ReservedRoots   []string
	Transfers       int
	UploadLimit     int64
	TransferQuantum int64
	BlockSize       int
	Insecure        bool
	Budget          *servers.TransferBudget
}

type Peer = sessionmodel.Peer
type Participant = sessionmodel.Participant
type Session = sessionmodel.Session
type Snapshot = sessionmodel.Snapshot
type ReceivingConfig = sessionmodel.ReceivingConfig
type PermanentStatus = sessionmodel.PermanentStatus
type CreateRequest = sessionmodel.CreateRequest
type Controller = sessionmodel.Controller
