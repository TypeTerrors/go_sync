package control

import (
	"context"
	"errors"
	"net/http"
)

type terminalHost interface {
	AttachTerminal() (string, func(), error)
	StartService() error
}

// serveTerminal uses a dedicated connection on the same private Unix socket.
// A client that disappears closes its lease even when it cannot run cleanup.
func serveTerminal(mux *http.ServeMux, host terminalHost) {
	mux.HandleFunc("POST /v1/terminal", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		id, release, err := host.AttachTerminal()
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		defer release()
		w.Header().Set("GoSync-Terminal", id)
		w.WriteHeader(http.StatusOK)
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		<-r.Context().Done()
	})
}

// HoldTerminal is called during startup, before handing the client to the UI.
// The startup deadline only applies to acquiring the lease. Client.Close or
// process exit releases it, independently of ordinary UI requests.
func (c *Client) HoldTerminal(startup context.Context) error {
	ctx, cancel := context.WithCancel(context.Background())
	stop := context.AfterFunc(startup, cancel)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://gosync/v1/terminal", nil)
	if err != nil {
		cancel()
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		cancel()
		return err
	}
	if !stop() || resp.StatusCode != http.StatusOK {
		cancel()
		resp.Body.Close()
		return errors.New("unable to attach to the temporary peer, reopen GoSync")
	}
	c.terminal = resp.Header.Get("GoSync-Terminal")
	c.release = func() {
		cancel()
		resp.Body.Close()
	}
	return nil
}

func (c *Client) StartService(ctx context.Context) error {
	return c.call(ctx, &request{Action: "start-service"}, nil)
}
