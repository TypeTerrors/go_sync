package main

import (
	"bufio"
	"crypto/hmac"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	"github.com/TypeTerrors/go_sync/internal/catalog"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	"github.com/charmbracelet/x/term"
	"golang.org/x/crypto/argon2"
)

// The network is independent of the display name, SSID and GoSync release.
// This derived key is as sensitive as the original phrase.
type lanSettings struct {
	Mode string `json:"mode"`
	Key  []byte `json:"key,omitempty"`
}

type lanInterfaceFlag struct{ opts *downloadOptions }

func listLANInterfaces() error {
	links, err := autolan.Links()
	if err != nil {
		return err
	}
	if len(links) == 0 {
		return errors.New("no running multicast interface with a private subnet")
	}
	for _, link := range links {
		fmt.Printf("%s\t%s\n", catalog.Clean(link.Name()), link.Address())
	}
	return nil
}

func (f lanInterfaceFlag) String() string {
	if f.opts == nil || f.opts.link == nil {
		return ""
	}
	return f.opts.link.Name()
}

func (f lanInterfaceFlag) Set(name string) error {
	if f.opts.link != nil {
		return errors.New("choose only one --lan-interface")
	}
	link, err := autolan.SelectLink(name)
	f.opts.link = link
	return err
}

// A selector is never permission to create or join an open network. Check
// before initializing a profile and again in a detached host after option load.
func (o downloadOptions) checkLink() error {
	if o.link == nil || len(o.networkKey) != 0 {
		return nil
	}
	saved, err := o.profile.networkSettings()
	if err != nil {
		return err
	}
	if saved == nil || !passwordLAN(saved.Mode) {
		return errors.New("--lan-interface requires a Named LAN or YOLO group, use --network - or --yolo")
	}
	return nil
}

func passwordLAN(mode string) bool { return mode == "named" || mode == autolan.YOLO }

func passwordMode(yolo bool) string {
	if yolo {
		return autolan.YOLO
	}
	return "named"
}

func readPasswordKey(s string, yolo bool) ([]byte, error) {
	if s == "-" {
		if term.IsTerminal(os.Stdin.Fd()) {
			if yolo {
				fmt.Fprintln(os.Stderr, "Everyone with the YOLO password can browse folder names, create or select an inbox,")
				fmt.Fprintln(os.Stderr, "edit destination labels and change how this computer receives files.")
				fmt.Fprint(os.Stderr, "YOLO group password: ")
			} else {
				fmt.Fprint(os.Stderr, "Shared network phrase: ")
			}
			b, err := term.ReadPassword(os.Stdin.Fd())
			fmt.Fprintln(os.Stderr)
			if err != nil {
				return nil, errors.New("cannot read network phrase")
			}
			s = string(b)
			clear(b)
		} else {
			line, err := bufio.NewReader(io.LimitReader(os.Stdin, 1027)).ReadString('\n')
			if err != nil && err != io.EOF {
				return nil, errors.New("cannot read network phrase")
			}
			s = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		}
	}
	return derivePasswordKey(s, yolo)
}

func derivePasswordKey(s string, yolo bool) ([]byte, error) {
	if strings.TrimSpace(s) == "" || !utf8.ValidString(s) || len(s) > 1024 || strings.ContainsAny(s, "\r\n\x00") {
		return nil, errors.New("use a nonempty single-line network phrase of at most 1024 bytes")
	}
	salt := "GoSync LAN v1 shared phrase"
	if yolo {
		salt = "GoSync YOLO v1 shared password"
	}
	return argon2.IDKey([]byte(s), []byte(salt), 3, 64*1024, 4, 32), nil
}

func (p downloadProfile) networkSettings() (*lanSettings, error) {
	b, err := os.ReadFile(p.path("group", "lan.json"))
	if os.IsNotExist(err) {
		return nil, nil
	} // pre-existing or explicitly invited group
	if err != nil {
		return nil, err
	}
	return decodeLANSettings(b)
}

func decodeLANSettings(b []byte) (*lanSettings, error) {
	var s lanSettings
	if json.Unmarshal(b, &s) != nil || !(s.Mode == "open" && s.Key == nil || passwordLAN(s.Mode) && len(s.Key) == 32) {
		return nil, errors.New("invalid LAN settings, refusing to share")
	}
	return &s, nil
}

func (o downloadOptions) checkSavedNetwork() error {
	s, err := o.profile.networkSettings()
	if err != nil {
		return err
	}
	if s != nil && (s.Mode == autolan.YOLO) != o.yolo {
		return errors.New("YOLO needs its own profile, use --setup or a separate --profile")
	}
	if s == nil || s.Mode != passwordMode(o.yolo) || !hmac.Equal(o.networkKey, s.Key) {
		return errors.New("network differs from this profile, check the phrase or choose a separate --profile")
	}
	return nil
}

func (o downloadOptions) checkRunningNetwork(s peerStatus) error {
	if o.link != nil && (!passwordLAN(s.LAN) || s.LANInterface != o.link.Name() || s.LANAddress != o.link.Address()) {
		return errors.New("peer is running on a different LAN interface, stop it before changing --lan-interface")
	}
	if len(o.networkKey) == 0 {
		return nil
	}
	if s.LAN != passwordMode(o.yolo) {
		if s.LAN == autolan.YOLO || o.yolo {
			return errors.New("this peer uses another group, choose --setup or a separate --profile for YOLO")
		}
		return errors.New("peer is already running in another mode, stop it before selecting a named network")
	}
	return o.checkSavedNetwork()
}

func (o *downloadOptions) prepareNetwork() error {
	if o.sendOnly {
		saved, err := o.profile.networkSettings()
		if err != nil {
			return err
		}
		if !o.temporary || saved == nil || saved.Mode != autolan.YOLO {
			return errSendOnly
		}
	}
	// The detached child reads a fixed length derived key from its private
	// stdin pipe. Neither its command line nor service settings carry secrets.
	if tag := os.Getenv("GOSYNC_LAN_KEY_STDIN"); tag != "" && o.owner == "detached" {
		if (tag != "1" && tag != autolan.YOLO) || len(o.networkKey) != 0 {
			return errors.New("invalid network selection from launcher")
		}
		o.yolo = tag == autolan.YOLO
		o.networkKey = make([]byte, 32)
		if _, err := io.ReadFull(os.Stdin, o.networkKey); err != nil {
			return errors.New("missing network key from launcher")
		}
	}
	if o.yolo && len(o.networkKey) != 32 {
		return errors.New("YOLO requires a password")
	}
	if len(o.networkKey) > 0 && (o.inviteOnly || o.localOnly || o.noMDNS || o.addresses != "") {
		return errors.New("enable LAN discovery and remove manual peers before choosing a network")
	}
	if err := o.checkLink(); err != nil {
		return err
	}
	var initial *lanSettings
	// Fresh local-only profiles must match the Solo wizard. A temporary
	// local-only override on an existing profile keeps its saved membership.
	if !o.localOnly && !o.inviteOnly && o.addresses == "" {
		initial = &lanSettings{Mode: "open"}
		if len(o.networkKey) > 0 {
			initial = &lanSettings{Mode: passwordMode(o.yolo), Key: o.networkKey}
		}
	}
	p := o.profile
	if err := p.initialize("", initial); err != nil {
		return err
	}
	s, err := p.networkSettings()
	if err != nil {
		return err
	}
	if s == nil {
		if len(o.networkKey) > 0 || o.link != nil {
			return errors.New("this profile uses invitations, choose a fresh --profile for a named LAN")
		}
		return nil
	}
	if o.inviteOnly || o.addresses != "" {
		return errors.New("use a separate invitation profile for a private group or manual addresses")
	}
	if len(o.networkKey) > 0 {
		if (s.Mode == autolan.YOLO) != o.yolo {
			return errors.New("YOLO needs its own profile, use --setup or a separate --profile")
		}
		if passwordLAN(s.Mode) && !hmac.Equal(s.Key, o.networkKey) {
			return errors.New("different network phrase, check it or use a new --profile")
		}
		s = initial
	}
	if o.noMDNS {
		o.localOnly = true
		o.mode = "off"
	}
	pair, err := tls.LoadX509KeyPair(p.path("group", "identity", "peer.pem"), p.path("group", "identity", "peer-key.pem"))
	if err != nil {
		return err
	}
	if s.Mode == autolan.YOLO {
		if o.localOnly {
			return errors.New("YOLO requires LAN discovery, use Solo for local downloads only")
		}
		o.yolo = true
		o.lan, err = autolan.NewYOLO(pair, s.Key, o.link)
	} else {
		o.lan, err = autolan.NewOnLink(pair, s.Key, o.link)
	}
	return err
}

// Called only by the host holding the exclusive control socket. A failed
// second launch cannot change an active peer's membership.
func (o downloadOptions) saveNetwork() error {
	if len(o.networkKey) > 0 {
		return statefile.Write(o.profile.path("group", "lan.json"), lanSettings{Mode: passwordMode(o.yolo), Key: o.networkKey})
	}
	return nil
}
