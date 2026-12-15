package main

import (
	"bytes"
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
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
)

// Standalone profiles persist their own key. Only the owner of an
// invitation group keeps an issuer key for additional devices.
type downloadProfile string

func (p downloadProfile) path(parts ...string) string {
	return filepath.Join(string(p), filepath.Join(parts...))
}
func (p downloadProfile) client() *control.Client {
	return control.NewClient(control.SocketPath(p.path("state")))
}
func (p downloadProfile) init(identity string) error {
	return p.initialize(identity, nil)
}

// A saved policy without its group can result from interrupted setup or an
// incomplete restore. Treating it as a fresh launch could silently replace a
// private identity with a new Open LAN peer. Check both before spawning a
// host (to explain the failure) and in the process that creates the identity.
func (p downloadProfile) hasGroup() (bool, error) {
	if _, err := os.Stat(p.path("group")); err == nil {
		return true, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	if _, err := os.Lstat(p.path("host-options.json")); err == nil {
		return false, errors.New("saved profile is missing its group, restore the original identity or use a new --profile")
	} else if !os.IsNotExist(err) {
		return false, err
	}
	return false, nil
}

func (p downloadProfile) initialize(identity string, lan *lanSettings) error {
	if exists, err := p.hasGroup(); err != nil {
		return err
	} else if exists {
		if identity != "" {
			return errors.New("this profile already has an identity, use --profile with a new directory")
		}
		return nil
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
		if lan != nil {
			// This peer has its own persistent leaf. There is no shared
			// issuer, and it cannot sign identities for other devices.
			if err = os.Remove(filepath.Join(ca, "ca-key.pem")); err != nil {
				return err
			}
			if err = statefile.Write(filepath.Join(tmp, "lan.json"), lan); err != nil {
				return err
			}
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
	host, err := reserveHost()
	if err != nil {
		return err
	}
	defer host.Close()
	if err := o.prepareNetwork(); err != nil {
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
	if o.lan != nil {
		return runHost(cfg, "", o.port, o.lan.Credentials(), o.lan.Credentials(), downloadHost, o.name, &o)
	}
	srv, cli, err := transport(cfg)
	if err != nil {
		return err
	}
	return runHost(cfg, "", o.port, srv, cli, downloadHost, o.name, &o)
}

func (p downloadProfile) launch(ctx context.Context, c *control.Client, flags []string, networkKey []byte, temporary, yolo bool) error {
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
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "GOSYNC_HOST_OWNER=") || strings.HasPrefix(v, "GOSYNC_BITTORRENTED_COOKIE=") || strings.HasPrefix(v, "GOSYNC_LAN_KEY_STDIN=")
	})
	if temporary {
		cmd.Env = append(cmd.Env, "GOSYNC_HOST_OWNER=terminal")
	} else {
		cmd.Env = append(cmd.Env, "GOSYNC_HOST_OWNER=detached")
	}
	if len(networkKey) > 0 {
		tag := "1"
		if yolo {
			tag = "yolo"
		}
		cmd.Env = append(cmd.Env, "GOSYNC_LAN_KEY_STDIN="+tag)
		cmd.Stdin = bytes.NewReader(networkKey)
	}
	cmd.Stdout, cmd.Stderr = out, out
	detachHost(cmd)
	if err = cmd.Start(); err != nil {
		return err
	}
	// Reap the child if it exits while the terminal is still open.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tick := time.NewTicker(75 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-exited:
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == exitHostRunning {
				return peerprofile.ErrHostRunning
			}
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
