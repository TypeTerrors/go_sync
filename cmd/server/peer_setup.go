package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
)

func pickStartup(ctx context.Context, dir string, setup bool) (peerprofile.Selection, error) {
	choices, err := peerprofile.Choices(dir)
	if err != nil {
		return peerprofile.Selection{}, err
	}
	if len(choices) == 1 {
		return choices[0], nil
	}
	if len(choices) == 0 && !setup {
		return peerprofile.Selection{Profile: filepath.Join(dir, "cascade")}, nil
	}
	var labels []string
	for _, s := range choices {
		kind := "Folder sync"
		if s.Profile != "" {
			kind = "Downloads"
		}
		labels = append(labels, kind+"  ·  "+s.Path())
	}
	if len(labels) == 0 {
		labels = []string{cascade.LocalOnly, cascade.CreateGroup, cascade.JoinGroup}
	}
	index, identity, err := cascade.Setup(ctx, labels)
	if err != nil {
		return peerprofile.Selection{}, err
	}
	if len(choices) > 0 {
		s := choices[index]
		return s, peerprofile.Save(dir, s)
	}
	if strings.HasPrefix(identity, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return peerprofile.Selection{}, err
		}
		identity = filepath.Join(home, identity[2:])
	}
	s := peerprofile.Selection{Profile: filepath.Join(dir, "cascade")}
	lock, err := peerprofile.Lock(ctx, s.Profile)
	if err != nil {
		return s, err
	}
	defer lock.Close()
	// A second launcher might have completed setup while the prompt was open.
	current, err := peerprofile.Choices(dir)
	if err != nil {
		return s, err
	}
	if len(current) != 0 {
		if len(current) == 1 && identity == "" {
			return current[0], nil
		}
		return s, errors.New("another window finished setup, reopen to choose a peer")
	}
	if labels[index] == cascade.LocalOnly {
		if err = statefile.Write(filepath.Join(s.Profile, "host-options.json"), map[string]string{"local-only": "true"}); err != nil {
			return s, err
		}
	}
	if err = downloadProfile(s.Profile).init(identity); err != nil {
		return s, err
	}
	return s, peerprofile.Save(dir, s)
}
