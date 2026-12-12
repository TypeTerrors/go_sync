package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/conf"
	"github.com/TypeTerrors/go_sync/internal/control"
)

// The standalone profile reuses the same CA and separate peer certificates
// as a managed GoSync group. Only the first machine keeps the issuer key.
type downloadProfile string

func (p downloadProfile) path(parts ...string) string {
	return filepath.Join(string(p), filepath.Join(parts...))
}
func (p downloadProfile) client() *control.Client {
	return control.NewClient(control.SocketPath(p.path("state")))
}
func (p downloadProfile) init(identity string) error {
	if _, err := os.Stat(p.path("group")); err == nil {
		if identity != "" {
			return errors.New("this profile already has an identity, use --profile with a new directory")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(string(p), 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(string(p), ".group-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	peer := filepath.Join(tmp, "identity")
	if identity == "" {
		ca := filepath.Join(tmp, "authority")
		hostname, err := os.Hostname()
		if err != nil {
			return err
		}
		if err = generateAuthority(ca, io.Discard); err != nil {
			return err
		}
		if err = generatePeer(ca, peer, hostname, 3650, io.Discard); err != nil {
			return err
		}
	} else {
		files := map[string][]byte{}
		for _, n := range []string{"ca.pem", "peer-key.pem", "peer.pem"} {
			b, err := os.ReadFile(filepath.Join(identity, n))
			if err != nil {
				return err
			}
			files[n] = b
		}
		pair, err := tls.X509KeyPair(files["peer.pem"], files["peer-key.pem"])
		if err != nil {
			return err
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(files["ca.pem"]) {
			return errors.New("invalid invitation authority")
		}
		cert, err := x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return err
		}
		for _, usage := range []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth} {
			if _, err = cert.Verify(x509.VerifyOptions{DNSName: "gosync", Roots: roots, KeyUsages: []x509.ExtKeyUsage{usage}}); err != nil {
				return err
			}
		}
		if err = writeIdentity(peer, files); err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(peer, "name"), []byte(cert.Subject.CommonName), 0600); err != nil {
			return err
		}
	}
	// Two UI launches can race. A complete nonempty group is immutable.
	if err = os.Rename(tmp, p.path("group")); err != nil && identity == "" {
		if _, statErr := os.Stat(p.path("group", "identity", "peer.pem")); statErr == nil {
			return nil
		}
	}
	return err
}

func (p downloadProfile) run(o downloadOptions) error {
	if err := p.init(""); err != nil {
		return err
	}
	if o.folder == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		o.folder = filepath.Join(home, "Downloads", "GoSync")
	}
	if o.incoming == "" {
		o.incoming = o.folder
	}
	peer := p.path("group", "identity")
	if o.name == "" {
		if label, err := os.ReadFile(filepath.Join(peer, "name")); err == nil {
			o.name = string(label)
		}
	}
	cfg := conf.Config{
		StateDir: p.path("state"), ReceiveFolder: o.incoming, ReceiveMode: o.mode, Port: strconv.Itoa(o.port), NoMDNS: o.noMDNS, NoDHT: o.noDHT, LocalOnly: o.localOnly,
		Peers: o.addresses, Fanout: o.fanout, ChunkSize: 64 << 10, Transfers: 2, TransferQuantum: 8 << 20, SyncInterval: time.Second,
		TLSCert: filepath.Join(peer, "peer.pem"), TLSCA: filepath.Join(peer, "ca.pem"), TLSKey: filepath.Join(peer, "peer-key.pem"),
	}
	srv, cli, err := transport(cfg)
	if err != nil {
		return err
	}
	return runHost(cfg, "", o.port, srv, cli, downloadHost, o.name, &o)
}

func (p downloadProfile) launch(ctx context.Context, c *control.Client, flags []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(string(p), 0700); err != nil {
		return err
	}
	out, err := os.OpenFile(p.path("host.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	cmd := exec.Command(exe, append([]string{"downloads", "host", "--profile", string(p)}, flags...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "GOSYNC_BITTORRENTED_COOKIE=") })
	cmd.Env = append(cmd.Env, "GOSYNC_HOST_OWNER=detached")
	cmd.Stdout, cmd.Stderr = out, out
	detachHost(cmd)
	if err = cmd.Start(); err != nil {
		return err
	}
	// Reap the child if it exits while the terminal is still open.
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tick := time.NewTicker(75 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			return fmt.Errorf("peer exited during startup, check %s", out.Name())
		case <-ctx.Done():
			return fmt.Errorf("unable to reach the downloads host, check %s: %w", out.Name(), ctx.Err())
		case <-tick.C:
			if _, err = c.DownloadView(ctx, ""); err == nil {
				return nil
			}
		}
	}
}
