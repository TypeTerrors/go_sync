// Package peerprofile resolves the common tray and terminal selection. It
// deliberately has no dependency on the sync engine or a desktop runtime.
package peerprofile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/configfile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
)

type Selection struct {
	Profile string `json:"profile,omitempty"`
	Config  string `json:"config,omitempty"`
	// Launch is set only by the wizard's explicit "Use now & make default".
	// It describes how to open a stopped downloads profile, never a live role.
	Launch string `json:"launch,omitempty"`
}

func (s Selection) Path() string {
	if s.Config != "" {
		return s.Config
	}
	return s.Profile
}

func (s Selection) Args() []string {
	if s.Config != "" {
		return []string{"--config", s.Config}
	}
	return []string{"--profile", s.Profile}
}

func Dir() (string, error) {
	name, err := configfile.DefaultPath()
	if err != nil {
		return "", err
	}
	return filepath.Dir(name), nil
}

func (s Selection) validate() error {
	if s.Launch != "" && (s.Profile == "" || s.Launch != Interactive && s.Launch != Service) {
		return errors.New("invalid downloads startup preference")
	}
	if (s.Profile == "") == (s.Config == "") || !filepath.IsAbs(s.Path()) || strings.ContainsAny(s.Path(), "\x00\r\n") {
		return errors.New("select one absolute GoSync configuration or profile path")
	}
	name := s.Config
	if s.Profile != "" {
		name = filepath.Join(s.Profile, "group", "identity", "peer.pem")
	}
	if st, err := os.Stat(name); err != nil {
		return fmt.Errorf("selected peer is unavailable, choose a profile with gosync peer select: %w", err)
	} else if !st.Mode().IsRegular() {
		return fmt.Errorf("expected a regular file at %s", name)
	}
	return nil
}

// Save pins an explicit choice without moving any settings or credentials.
func Save(dir string, s Selection) error {
	if err := s.validate(); err != nil {
		return err
	}
	return statefile.Write(filepath.Join(dir, "selected-peer.json"), s)
}

// Pinned reads the explicit selection without searching for legacy peers.
func Pinned(dir string) (Selection, error) {
	var s Selection
	b, err := os.ReadFile(filepath.Join(dir, "selected-peer.json"))
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(b, &s); err != nil {
		return Selection{}, fmt.Errorf("read selected peer: %w", err)
	}
	return s, s.validate()
}

// Choices returns an empty slice on a fresh install. Before the first explicit
// selection, preserve all distinct legacy candidates for a one-time decision.
func Choices(dir string) ([]Selection, error) {
	path := func(name string) string { return filepath.Join(dir, name) }
	if s, err := Pinned(dir); err != nil {
		return nil, err
	} else if s.Path() != "" {
		return []Selection{s}, nil
	}
	var list []Selection
	add := func(item Selection) error {
		if err := item.validate(); err != nil {
			return err
		}
		for _, current := range list {
			a, _ := os.Stat(item.Path())
			b, _ := os.Stat(current.Path())
			if item.Path() == current.Path() || (a != nil && b != nil && os.SameFile(a, b)) {
				return nil
			}
		}
		list = append(list, item)
		return nil
	}
	if b, err := os.ReadFile(path("desktop.json")); err == nil {
		var d struct {
			Config string `json:"config"`
		}
		if err = json.Unmarshal(b, &d); err != nil {
			return nil, fmt.Errorf("read desktop preferences: %w", err)
		}
		if err = add(Selection{Config: d.Config}); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	for _, name := range []string{"default.yaml", "default.json"} {
		if _, err := os.Stat(path(name)); err == nil {
			if err = add(Selection{Config: path(name)}); err != nil {
				return nil, err
			}
			break // Same precedence as the existing daemon command.
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	if _, err := os.Stat(path("cascade/group")); err == nil {
		if err = add(Selection{Profile: path("cascade")}); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return list, nil
}

func Resolve(dir string) (Selection, error) {
	list, err := Choices(dir)
	if err != nil {
		return Selection{}, err
	}
	if len(list) == 0 {
		return Selection{Profile: filepath.Join(dir, "cascade")}, nil
	}
	if len(list) > 1 {
		var hints []string
		for _, s := range list {
			hints = append(hints, fmt.Sprintf("gosync peer select %s %q", s.Args()[0], s.Path()))
		}
		return Selection{}, fmt.Errorf("multiple GoSync profiles, choose one before continuing:\n%s", strings.Join(hints, "\n"))
	}
	return list[0], nil
}
