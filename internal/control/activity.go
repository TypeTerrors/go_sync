package control

import (
	"context"
	"errors"
	"fmt"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	sessions "github.com/TypeTerrors/go_sync/internal/sessionmodel"
)

// Activity describes one host, including independent jobs and their owner.
// It is available only over the local same-user control socket.
type Activity struct {
	Role             string                    `json:"role,omitempty"`
	Terminals        int                       `json:"terminals,omitempty"`
	CanSwitch        bool                      `json:"can_switch,omitempty"`
	TransferFolder   string                    `json:"transfer_folder,omitempty"`
	TransferMode     string                    `json:"transfer_mode,omitempty"`
	PID              int                       `json:"pid"`
	Owner            string                    `json:"owner"`
	Version          string                    `json:"version"`
	Updated          time.Time                 `json:"updated"`
	Group            string                    `json:"group,omitempty"`
	StateDir         string                    `json:"state_dir"`
	LocalOnly        bool                      `json:"local_only"`
	Insecure         bool                      `json:"insecure"`
	Discovery        bool                      `json:"discovery"`
	LAN              string                    `json:"lan,omitempty"`
	LANInterface     string                    `json:"lan_interface,omitempty"`
	LANAddress       string                    `json:"lan_address,omitempty"`
	Fanout           int                       `json:"fanout"`
	Port             int                       `json:"port"`
	Permanent        *sessions.PermanentStatus `json:"permanent,omitempty"`
	Transfers        []Transfer                `json:"transfers,omitempty"`
	ActiveTransfers  int                       `json:"active_transfers"`
	PendingTransfers int                       `json:"pending_transfers"`
	Downloads        dm.Activity               `json:"downloads"`
}

type Transfer struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	State string `json:"state"`
	Role  string `json:"role"`
}

func (a Activity) Busy() bool {
	return a.ActiveTransfers > 0 || a.Downloads.Active > 0 || a.Downloads.Mirroring > 0 || a.Permanent != nil && a.Permanent.Running
}

// StateInUse checks the same kernel-held lock as Activity during shutdown.
// A stale socket left by a crash does not count. No listener or file is created.
func StateInUse(state string) (bool, error) {
	return endpointOwned(SocketPath(state))
}

func (c *Client) Activity(ctx context.Context) (Activity, error) {
	var out Activity
	err := c.call(ctx, &request{Action: "activity"}, &out)
	if errors.Is(err, ErrUnavailable) {
		// Only retry a read. Replaying a control action here could start a
		// second download or change a destination twice.
		wait, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		for errors.Is(err, ErrUnavailable) {
			owned, checkErr := endpointOwned(c.socket)
			if checkErr != nil {
				return out, fmt.Errorf("check peer ownership: %w", checkErr)
			}
			if !owned {
				return out, err
			}
			select {
			case <-wait.Done():
				return out, fmt.Errorf("peer still owns its state during startup or shutdown: %w", wait.Err())
			case <-time.After(25 * time.Millisecond):
			}
			err = c.call(wait, &request{Action: "activity"}, &out)
		}
	}
	if err == nil && (out.PID <= 0 || out.Owner == "" || out.StateDir == "") {
		err = fmt.Errorf("invalid GoSync peer response")
	}
	return out, err
}
