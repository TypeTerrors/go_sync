package autolan

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"io"
	"math/big"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/grandcat/zeroconf"
)

var subnet = []netip.Prefix{netip.MustParsePrefix("192.168.23.0/24")}
var endpointA = netip.MustParseAddrPort("192.168.23.1:41001")
var endpointB = netip.MustParseAddrPort("192.168.23.2:41002")

func node(t *testing.T, key []byte) *Network {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Twin"}, DNSNames: []string{"gosync"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	n, err := New(tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}, key)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func advert(n *Network, ap netip.AddrPort) *zeroconf.ServiceEntry {
	e := zeroconf.NewServiceEntry("gs-"+n.id+"-fixture00001", service, "local.")
	e.TTL = 120
	e.Port = int(ap.Port())
	e.AddrIPv4 = []net.IP{ap.Addr().AsSlice()}
	e.Text = n.advertisement()
	return e
}

// Keep the clock still so enumeration, transport and key replacement all
// see exactly the same instant. No browser, multicast or socket is started.
func TestNamedEndpointExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		key := bytes.Repeat([]byte{5}, 32)
		a, b, other := node(t, key), node(t, key), node(t, key)
		for _, age := range []time.Duration{-1, 0, lifetime - time.Nanosecond, lifetime, lifetime + time.Nanosecond} {
			original := endpoint{cert: b.pair.Leaf, seen: time.Now().Add(-age)}
			a.peers[endpointB] = original
			active := age >= 0 && age < lifetime
			for _, client := range []bool{true, false} {
				_, err := a.tlsConfig(endpointB, client, subnet)
				if (err == nil) != active {
					t.Errorf("age %s, client %v: inconsistent transport pin, err %v", age, client, err)
				}
			}
			if (len(a.Addresses()) == 1) != active {
				t.Errorf("age %s: inconsistent discovery expiry", age)
			}
			// Repeat without relying on Addresses having pruned stale entries.
			a.peers[endpointB] = original
			a.observe(advert(other, endpointB), subnet)
			if a.peers[endpointB].cert.Equal(b.pair.Leaf) != active {
				t.Errorf("age %s: inconsistent key replacement", age)
			}
			if !active && !a.peers[endpointB].cert.Equal(other.pair.Leaf) {
				t.Fatal("fresh announcement did not restore discovery")
			}
			if _, err := a.tlsConfig(endpointB, true, subnet); err != nil {
				t.Fatal("no pin after rediscovery", err)
			}
		}
	})
}

func TestDiscoveryRejectsUnverifiedClaims(t *testing.T) {
	a, b := node(t, nil), node(t, nil)
	for name, alter := range map[string]func(*zeroconf.ServiceEntry){
		"self":                  func(e *zeroconf.ServiceEntry) { *e = *advert(a, endpointB) },
		"wrong fingerprint":     func(e *zeroconf.ServiceEntry) { e.Instance = "gs-" + strings.Repeat("1", 32) + "-fixture00001" },
		"incompatible protocol": func(e *zeroconf.ServiceEntry) { e.Text[0] = "protocol=999" },
		"wrong mode":            func(e *zeroconf.ServiceEntry) { e.Text[1] = "mode=named" },
		"broken certificate":    func(e *zeroconf.ServiceEntry) { e.Text[2] = "cert=!" },
		"wrong port":            func(e *zeroconf.ServiceEntry) { e.Port = 65536 },
		"withdrawal":            func(e *zeroconf.ServiceEntry) { e.TTL = 0 },
		"routed":                func(e *zeroconf.ServiceEntry) { e.AddrIPv4 = []net.IP{net.ParseIP("192.168.24.1")} },
		"global":                func(e *zeroconf.ServiceEntry) { e.AddrIPv4 = []net.IP{net.ParseIP("203.0.113.10")} },
		"loopback":              func(e *zeroconf.ServiceEntry) { e.AddrIPv4 = []net.IP{net.ParseIP("127.0.0.1")} },
	} {
		t.Run(name, func(t *testing.T) {
			e := advert(b, endpointB)
			alter(e)
			a.observe(e, subnet)
			if len(a.Addresses()) != 0 {
				t.Fatal("admitted invalid peer")
			}
		})
	}
	e := advert(b, endpointB)
	a.observe(e, subnet)
	a.observe(e, subnet)
	a.observe(advert(node(t, nil), endpointB), subnet)
	if !slices.Equal(a.Addresses(), []string{endpointB.String()}) || !a.peers[endpointB].cert.Equal(b.pair.Leaf) {
		t.Fatal("duplicate or replacement pin")
	}
	if _, err := a.tlsConfig(endpointB, true, nil); err == nil {
		t.Fatal("old link accepted after network change")
	}
	if _, err := a.tlsConfig(netip.AddrPortFrom(endpointB.Addr(), 41004), true, subnet); err == nil {
		t.Fatal("wrong endpoint accepted")
	}
	a.peers[endpointB] = endpoint{cert: b.pair.Leaf, seen: time.Now().Add(-2 * lifetime)}
	if _, err := a.tlsConfig(endpointB, true, subnet); err == nil || len(a.Addresses()) != 0 {
		t.Fatal("expired pin retained")
	}
}

func TestPrivateNetworkAdvertisements(t *testing.T) {
	key := bytes.Repeat([]byte("x"), 32)
	b := node(t, key)
	for _, part := range b.advertisement() {
		if len(part) > 255 || strings.Contains(part, string(key)) || strings.Contains(part, base64.RawStdEncoding.EncodeToString(key)) {
			t.Fatal("bad TXT record")
		}
	}
	if _, err := New(b.pair, []byte("bad")); err == nil {
		t.Fatal("accepted short network key")
	}
}

func TestOriginProofSurvivesOnlyGenuineRelay(t *testing.T) {
	a, b := node(t, nil), node(t, nil)
	job, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := a.SignOrigin(job)
	if err != nil || !b.VerifyOrigin(proof, a.id, job) {
		t.Fatal("cannot verify source", err)
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if b.VerifyOrigin(proof, b.id, job) || b.VerifyOrigin(proof, a.id, other) || b.VerifyOrigin(nil, a.id, job) ||
		node(t, make([]byte, 32)).VerifyOrigin(proof, a.id, job) {
		t.Fatal("accepted false claim")
	}
	proof.Signature[0] ^= 1
	if b.VerifyOrigin(proof, a.id, job) {
		t.Fatal("allowed tampering")
	}
}

func TestHandshakeAndKeyConfirmation(t *testing.T) {
	key := bytes.Repeat([]byte("k"), 32)
	for _, tc := range []string{"matching", "YOLO", "YOLO to named", "named to YOLO", "wrong phrase", "copied client identity", "copied server identity", "replay", "reflection"} {
		t.Run(tc, func(t *testing.T) {
			a, b, c := node(t, key), node(t, key), node(t, key)
			yolo := func(original *Network) *Network {
				n, err := NewYOLO(original.pair, key, nil)
				if err != nil || n.Mode() != YOLO || !slices.Equal(n.advertisement(), original.advertisement()) || bytes.Equal(n.key, original.key) {
					t.Fatal("YOLO must use separate proofs and a generic private advertisement", err)
				}
				return n
			}
			if tc == "YOLO" || tc == "YOLO to named" {
				a = yolo(a)
			}
			if tc == "YOLO" || tc == "named to YOLO" {
				b = yolo(b)
			}
			var replayed []byte
			for attempt := 0; attempt < 2; attempt++ {
				a.observe(advert(b, endpointB), subnet)
				b.observe(advert(a, endpointA), subnet)
				client, err := a.tlsConfig(endpointB, true, subnet)
				if err != nil {
					t.Fatal(err)
				}
				server, err := b.tlsConfig(endpointA, false, subnet)
				if err != nil {
					t.Fatal(err)
				}
				if tc == "copied client identity" {
					client.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &c.pair, nil }
				}
				if tc == "copied server identity" {
					server.Certificates = []tls.Certificate{c.pair}
				}
				if tc == "wrong phrase" {
					b.key[0] ^= 1
				}
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer ln.Close()
				conn, err := net.Dial("tcp", ln.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				accepted, err := ln.Accept()
				if err != nil {
					t.Fatal(err)
				}
				defer accepted.Close()
				deadline, _ := ctx.Deadline()
				accepted.SetDeadline(deadline)
				conn.SetDeadline(deadline)
				left, right := tls.Client(conn, client), tls.Server(accepted, server)
				done := make(chan error, 1)
				go func() {
					err := right.HandshakeContext(ctx)
					if err == nil {
						err = confirm(right, right.ConnectionState(), b.key, false)
					}
					if err != nil {
						accepted.Close()
					}
					done <- err
				}()
				err = left.HandshakeContext(ctx)
				var transcript bytes.Buffer
				if err == nil {
					err = confirm(struct {
						io.Reader
						io.Writer
					}{left, io.MultiWriter(left, &transcript)}, left.ConnectionState(), a.key, true)
				}
				if err != nil {
					conn.Close()
				}
				peerErr := <-done
				if ctx.Err() != nil {
					t.Fatal("handshake timed out")
				}
				if tc == "matching" || tc == "YOLO" || tc == "replay" || tc == "reflection" {
					if err != nil || peerErr != nil {
						t.Fatal(err, peerErr)
					}
					if tc == "reflection" {
						input := bytes.NewBuffer(bytes.Clone(transcript.Bytes()))
						if confirm(input, left.ConnectionState(), a.key, true) == nil {
							t.Fatal("accepted reflected proof")
						}
					}
					if tc == "replay" {
						if attempt == 1 && confirm(bytes.NewBuffer(replayed), right.ConnectionState(), b.key, false) == nil {
							t.Fatal("accepted replay")
						}
						replayed = bytes.Clone(transcript.Bytes())
					}
				} else if err == nil || peerErr == nil {
					t.Fatalf("unexpected success: %v %v", err, peerErr)
				}
				if tc != "replay" {
					break
				}
			}
		})
	}
}
