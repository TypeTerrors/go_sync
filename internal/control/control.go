// Package control exposes local-user commands over a private Unix socket.
// Peer RPCs never expose these arbitrary local folder selection operations.
package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	sessions "github.com/TypeTerrors/go_sync/internal/sessionmodel"
)

var ErrUnavailable = errors.New("GoSync local controller is unavailable")

type request struct {
	Action      string                 `json:"action"`
	ID          string                 `json:"id,omitempty"`
	Folder      string                 `json:"folder,omitempty"`
	Address     string                 `json:"address,omitempty"`
	Create      sessions.CreateRequest `json:"create,omitempty"`
	Enabled     bool                   `json:"enabled,omitempty"`
	Destination *dm.DestinationRequest `json:"destination,omitempty"`
	Admin       *dm.AdminRequest       `json:"admin,omitempty"`
	Settings    *dm.SettingsRequest    `json:"settings,omitempty"`
	Download    *dm.Request            `json:"download,omitempty"`
}

type DownloadHost interface {
	Snapshot() dm.Snapshot
	DownloadView(string) dm.Snapshot
	Action(context.Context, dm.Request) (string, error)
}

type response struct {
	Existing string          `json:"existing,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
	Error    string          `json:"error,omitempty"`
}

// Keep an explicit host rejection distinct from losing the local socket
// while an edit may already have reached the remote device.
type hostError string

func (e hostError) Error() string { return string(e) }

type Server struct{ server *http.Server }

type userListener struct{ net.Listener }

func (l userListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if checkPeerUser(conn) == nil {
			return conn, nil
		}
		conn.Close()
	}
}

// Serve does not own the controller's lifetime. Closing a client or this server
// never stops a job. The host shuts jobs down explicitly during daemon exit.
func Serve(listener net.Listener, controller sessions.Controller, permanent func(context.Context, bool) error, downloads ...DownloadHost) *Server {
	mux := http.NewServeMux()
	if host, ok := controller.(terminalHost); ok {
		serveTerminal(mux, host)
	}
	write := func(w http.ResponseWriter, result any, err error) {
		w.Header().Set("Content-Type", "application/json")
		r := response{}
		if err != nil {
			r.Error = err.Error()
			var existing dm.ExistingJob
			if errors.As(err, &existing) {
				r.Existing = existing.ID
			}
			w.WriteHeader(http.StatusBadRequest)
		} else if result != nil {
			r.Data, err = json.Marshal(result)
			if err != nil {
				r.Error = err.Error()
				w.WriteHeader(http.StatusInternalServerError)
			}
		}
		_ = json.NewEncoder(w).Encode(r)
	}
	mux.HandleFunc("/v1/snapshot", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		write(w, controller.Snapshot(), nil)
	})
	mux.HandleFunc("/v1/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		decoder.DisallowUnknownFields()
		var req request
		if err := decoder.Decode(&req); err != nil {
			write(w, nil, err)
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			write(w, nil, fmt.Errorf("expected one JSON request"))
			return
		}
		var result any
		var err error
		switch req.Action {
		case "check-exit":
			if len(downloads) == 0 {
				err = errors.New("no download host")
			} else if host, ok := downloads[0].(interface {
				CheckExit(context.Context, string) (dm.ExitReport, error)
			}); ok {
				result, err = host.CheckExit(r.Context(), req.ID)
			} else {
				err = errors.New("update GoSync to check delivery")
			}
		case "start-service":
			if host, ok := controller.(terminalHost); ok {
				err = host.StartService()
			} else {
				err = errors.New("update GoSync to start a service")
			}
		case "activity":
			if host, ok := controller.(interface{ Activity() Activity }); ok {
				result = host.Activity()
			} else {
				err = errors.New("update the GoSync host to view activity")
			}
		case "peer-admin":
			if len(downloads) == 0 || req.Admin == nil {
				err = errors.New("missing local administration request")
			} else if host, ok := downloads[0].(dm.AdminHost); ok {
				result, err = host.Admin(r.Context(), *req.Admin)
			} else {
				err = errors.New("update the local host to manage administrator grants")
			}
		case "peer-settings":
			if len(downloads) == 0 || req.Settings == nil {
				err = errors.New("missing peer settings request")
			} else if host, ok := downloads[0].(dm.SettingsHost); ok {
				result, err = host.PeerSettings(r.Context(), *req.Settings)
			} else {
				err = errors.New("update the local host to manage peer settings")
			}
		case "destinations":
			if len(downloads) == 0 || req.Destination == nil {
				err = errors.New("missing download host or destination request")
			} else if host, ok := downloads[0].(dm.DestinationHost); ok {
				result, err = host.Destinations(r.Context(), *req.Destination)
			} else {
				err = errors.New("update the GoSync host to manage destinations")
			}
		case "downloads", "download-view", "download":
			if len(downloads) == 0 {
				err = errors.New("downloads unavailable on this daemon")
			} else if req.Action == "downloads" {
				result = downloads[0].Snapshot()
			} else if req.Action == "download-view" {
				result = downloads[0].DownloadView(req.ID)
			} else if req.Download == nil {
				err = errors.New("missing download request")
			} else {
				result, err = downloads[0].Action(r.Context(), *req.Download)
			}
		case "create":
			result, err = controller.Create(r.Context(), req.Create)
		case "accept":
			result, err = controller.Accept(r.Context(), req.ID, req.Folder)
		case "finish":
			err = controller.Finish(r.Context(), req.ID)
		case "cancel":
			err = controller.Cancel(r.Context(), req.ID)
		case "resume":
			err = controller.Resume(r.Context(), req.ID)
		case "add-peer":
			result, err = controller.AddPeer(r.Context(), req.Address)
		case "permanent":
			if permanent == nil {
				err = fmt.Errorf("no permanent synchronization job is configured")
			} else {
				err = permanent(r.Context(), req.Enabled)
			}
		default:
			err = fmt.Errorf("unknown local control action")
		}
		write(w, result, err)
	})
	s := &Server{server: &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 4096}}
	go func() { _ = s.server.Serve(userListener{listener}) }()
	return s
}
func (s *Server) Close() error { return s.server.Close() }

type Client struct {
	socket    string
	http      *http.Client
	transport *http.Transport
	release   func()
	terminal  string
}

func NewClient(socket string) *Client {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		if err = checkPeerUser(conn); err != nil {
			conn.Close()
			return nil, err
		}
		return conn, nil
	}}
	return &Client{socket: socket, http: &http.Client{Transport: transport}, transport: transport}
}
func (c *Client) Close() {
	if c.release != nil {
		c.release()
		c.release = nil
	}
	c.transport.CloseIdleConnections()
}

func (c *Client) call(ctx context.Context, req *request, output any) error {
	method, endpoint := http.MethodGet, "/v1/snapshot"
	var body io.Reader
	if req != nil {
		method, endpoint = http.MethodPost, "/v1/action"
		data, err := json.Marshal(req)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	r, err := http.NewRequestWithContext(ctx, method, "http://gosync"+endpoint, body)
	if err != nil {
		return err
	}
	if req != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var result response
	limit := int64(8 << 20)
	if req != nil && (req.Action == "downloads" || req.Action == "download-view") {
		// Up to 64 devices can each send two 128 KiB bitmaps, encoded
		// in base64, in addition to the file metadata for a large job.
		limit = 64 << 20
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(&result); err != nil {
		return fmt.Errorf("invalid local control response: %w", err)
	}
	if result.Error != "" {
		if result.Existing != "" {
			return dm.ExistingJob{ID: result.Existing}
		}
		return hostError(result.Error)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("local control returned HTTP %d", resp.StatusCode)
	}
	if output != nil {
		return json.Unmarshal(result.Data, output)
	}
	return nil
}
func (c *Client) Snapshot(ctx context.Context) (sessions.Snapshot, error) {
	var out sessions.Snapshot
	err := c.call(ctx, nil, &out)
	if err == nil && out.Protocol != sessions.Protocol {
		err = fmt.Errorf("incompatible local control protocol %d", out.Protocol)
	}
	return out, err
}

func (c *Client) CheckExit(ctx context.Context) (dm.ExitReport, error) {
	var report dm.ExitReport
	err := c.call(ctx, &request{Action: "check-exit", ID: c.terminal}, &report)
	return report, err
}

func (c *Client) Downloads(ctx context.Context) (dm.Snapshot, error) {
	var out dm.Snapshot
	err := c.call(ctx, &request{Action: "downloads"}, &out)
	return out, err
}

func (c *Client) DownloadView(ctx context.Context, id string) (dm.Snapshot, error) {
	var out dm.Snapshot
	err := c.call(ctx, &request{Action: "download-view", ID: id}, &out)
	return out, err
}

func (c *Client) Admin(ctx context.Context, cmd dm.AdminRequest) (dm.AdminBook, error) {
	var out dm.AdminBook
	err := c.call(ctx, &request{Action: "peer-admin", Admin: &cmd}, &out)
	return out, err
}

func (c *Client) PeerSettings(ctx context.Context, cmd dm.SettingsRequest) (dm.PeerSettings, error) {
	var out dm.PeerSettings
	err := c.call(ctx, &request{Action: "peer-settings", Settings: &cmd}, &out)
	var reply hostError
	if err != nil && cmd.Edit != nil && !errors.As(err, &reply) {
		return dm.PeerSettings{}, errors.New("result unknown · reconnect and refresh the receiver")
	}
	return out, err
}

func (c *Client) Destinations(ctx context.Context, cmd dm.DestinationRequest) (dm.DestinationBook, error) {
	var out dm.DestinationBook
	err := c.call(ctx, &request{Action: "destinations", Destination: &cmd}, &out)
	return out, err
}

func (c *Client) Download(ctx context.Context, cmd dm.Request) (string, error) {
	var id string
	err := c.call(ctx, &request{Action: "download", Download: &cmd}, &id)
	return id, err
}
func (c *Client) Create(ctx context.Context, req sessions.CreateRequest) (sessions.Session, error) {
	var out sessions.Session
	err := c.call(ctx, &request{Action: "create", Create: req}, &out)
	return out, err
}
func (c *Client) Accept(ctx context.Context, id, folder string) (sessions.Session, error) {
	var out sessions.Session
	err := c.call(ctx, &request{Action: "accept", ID: id, Folder: folder}, &out)
	return out, err
}
func (c *Client) Finish(ctx context.Context, id string) error {
	return c.call(ctx, &request{Action: "finish", ID: id}, nil)
}
func (c *Client) Cancel(ctx context.Context, id string) error {
	return c.call(ctx, &request{Action: "cancel", ID: id}, nil)
}
func (c *Client) Resume(ctx context.Context, id string) error {
	return c.call(ctx, &request{Action: "resume", ID: id}, nil)
}
func (c *Client) Permanent(ctx context.Context, enabled bool) error {
	return c.call(ctx, &request{Action: "permanent", Enabled: enabled}, nil)
}
func (c *Client) AddPeer(ctx context.Context, address string) (sessions.Peer, error) {
	var out sessions.Peer
	err := c.call(ctx, &request{Action: "add-peer", Address: address}, &out)
	return out, err
}
