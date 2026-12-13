package autolan

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/netip"
	"time"

	"google.golang.org/grpc/credentials"
)

// Only the advertised non-CA leaves on this link are eligible. Standard
// TLS verifies possession, validity, EKU and the exact certificate. Named
// peers must also prove network membership before gRPC sees the connection.
type transport struct{ n *Network }

func (n *Network) Credentials() credentials.TransportCredentials { return transport{n} }
func (t transport) Clone() credentials.TransportCredentials      { return t }
func (transport) Info() credentials.ProtocolInfo {
	return credentials.ProtocolInfo{SecurityProtocol: "tls", SecurityVersion: "1.3", ServerName: "gosync"}
}
func (transport) OverrideServerName(string) error { return errors.New("fixed LAN peer name") }

func (n *Network) tlsConfig(addr netip.AddrPort, client bool, prefixes []netip.Prefix) (*tls.Config, error) {
	ip := addr.Addr().Unmap()
	if !onLink(ip, prefixes) {
		return nil, errors.New("peer outside the directly connected LAN")
	}
	roots := x509.NewCertPool()
	var pinned []*x509.Certificate
	n.mu.RLock()
	now := time.Now()
	for ap, p := range n.peers {
		if ap.Addr() == ip && (!client || ap.Port() == addr.Port()) && p.current(now) {
			roots.AddCert(p.cert)
			pinned = append(pinned, p.cert)
		}
	}
	n.mu.RUnlock()
	if len(pinned) == 0 {
		return nil, errors.New("peer has no matching local advertisement")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true, Certificates: []tls.Certificate{n.pair}}
	cfg.VerifyConnection = func(s tls.ConnectionState) error {
		if len(s.PeerCertificates) == 1 {
			for _, cert := range pinned {
				if cert.Equal(s.PeerCertificates[0]) {
					return nil
				}
			}
		}
		return errors.New("LAN peer certificate changed")
	}
	if client {
		cfg.RootCAs = roots
		cfg.ServerName = "gosync"
		// The listed anchors are exact leaves, not their issuing CAs.
		cfg.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &n.pair, nil }
	} else {
		cfg.ClientCAs = roots
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return cfg, nil
}

func (t transport) ClientHandshake(ctx context.Context, _ string, raw net.Conn) (net.Conn, credentials.AuthInfo, error) {
	return t.handshake(ctx, raw, true)
}
func (t transport) ServerHandshake(raw net.Conn) (net.Conn, credentials.AuthInfo, error) {
	return t.handshake(context.Background(), raw, false)
}

func (t transport) handshake(ctx context.Context, raw net.Conn, client bool) (net.Conn, credentials.AuthInfo, error) {
	addr, err := netip.ParseAddrPort(raw.RemoteAddr().String())
	if err != nil {
		return nil, nil, err
	}
	var prefixes []netip.Prefix
	if link := t.n.link; link != nil {
		local, err := netip.ParseAddrPort(raw.LocalAddr().String())
		if err != nil || local.Addr().Unmap() != link.prefix.Addr() {
			return nil, nil, errors.New("connection outside the selected LAN interface")
		}
		if err := link.current(); err != nil {
			return nil, nil, err
		}
		prefixes = []netip.Prefix{link.prefix}
	} else {
		_, prefixes = interfaces()
	}
	cfg, err := t.n.tlsConfig(addr, client, prefixes)
	if err != nil {
		return nil, nil, err
	}
	creds := credentials.NewTLS(cfg)
	var conn net.Conn
	var auth credentials.AuthInfo
	if client {
		conn, auth, err = creds.ClientHandshake(ctx, "gosync", raw)
	} else {
		conn, auth, err = creds.ServerHandshake(raw)
	}
	if err != nil {
		return nil, nil, err
	}
	if len(t.n.key) > 0 {
		deadline := time.Now().Add(4 * time.Second)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		if err = conn.SetDeadline(deadline); err == nil {
			info := auth.(credentials.TLSInfo)
			err = confirm(conn, info.State, t.n.key, client)
		}
		if err != nil {
			conn.Close()
			return nil, nil, errors.New("LAN network proof failed")
		}
		if err = conn.SetDeadline(time.Time{}); err != nil {
			conn.Close()
			return nil, nil, err
		}
	}
	return conn, auth, nil
}

// Bind the two role-specific proofs to the TLS 1.3 handshake (including
// both certificates). A captured proof cannot be replayed or reflected.
func confirm(conn io.ReadWriter, state tls.ConnectionState, key []byte, client bool) error {
	binding, err := state.ExportKeyingMaterial("EXPORTER-GoSync-LAN-v1", nil, sha256.Size)
	if err != nil {
		return err
	}
	proof := func(role string) []byte {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(role))
		mac.Write(binding)
		return mac.Sum(nil)
	}
	send := func(role string) error {
		_, err := conn.Write(proof(role))
		return err
	}
	check := func(role string) error {
		var received [sha256.Size]byte
		if _, err := io.ReadFull(conn, received[:]); err != nil {
			return err
		}
		if !hmac.Equal(proof(role), received[:]) {
			return errors.New("wrong network")
		}
		return nil
	}
	if client {
		if err := send("client"); err != nil {
			return err
		}
		return check("server")
	}
	if err := check("client"); err != nil {
		return err
	}
	return send("server")
}
