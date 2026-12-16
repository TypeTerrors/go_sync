package catalog

import (
	"encoding/base32"
	"encoding/hex"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/anacrolix/torrent/metainfo"
)

type Batch struct {
	Provider string
	Results  []Result
	Err      error
	hidden   map[string]bool
}

func (s Settings) EnabledCount() int {
	n := 0
	for _, p := range s.Providers {
		if !s.Disabled[p.Name] {
			n++
		}
	}
	return n
}

// Magnet accepts the common hex and base32 forms of a v1 info hash, as
// well as a full v1/v2 magnet. Keep tracker and display-name parameters.
func Magnet(input string) (string, bool) {
	q := strings.TrimSpace(input)
	switch len(q) {
	case 32:
		hash, err := base32.StdEncoding.DecodeString(strings.ToUpper(q))
		if err == nil {
			q = hex.EncodeToString(hash)
		}
	case 64:
		if _, err := hex.DecodeString(q); err == nil {
			q = "magnet:?xt=urn:btmh:1220" + strings.ToLower(q)
		}
	}
	if len(q) == 40 {
		if _, err := hex.DecodeString(q); err == nil {
			q = "magnet:?xt=urn:btih:" + strings.ToLower(q)
		}
	}
	if !strings.HasPrefix(strings.ToLower(q), "magnet:?") {
		return "", false
	}
	if m, err := metainfo.ParseMagnetV2Uri(q); err != nil || !m.InfoHash.Ok && !m.V2InfoHash.Ok {
		return "", false
	}
	return q, true
}

// InfoHash returns the public content identifier without any private
// tracker parameters supplied by the user.
func InfoHash(magnet string) string {
	m, err := metainfo.ParseMagnetV2Uri(magnet)
	if err != nil {
		return ""
	}
	if m.InfoHash.Ok {
		return m.InfoHash.Value.HexString()
	}
	if m.V2InfoHash.Ok {
		return hex.EncodeToString(m.V2InfoHash.Value[:])
	}
	return ""
}

// Recognize even a malformed or partially pasted address. A private link
// with a bad escape must be rejected locally, never sent as a search term.
func Direct(q string) bool {
	q = strings.TrimSpace(q)
	if filepath.IsAbs(q) || strings.HasPrefix(q, "~/") {
		return true
	}
	if scheme, rest, ok := strings.Cut(q, ":"); ok && !strings.ContainsAny(scheme, " \t\n") {
		switch strings.ToLower(scheme) {
		case "magnet", "http", "https", "file":
			return true
		}
		return strings.HasPrefix(rest, "//")
	}
	_, ok := Magnet(q)
	return ok
}
func Kind(q string) string {
	if _, ok := Magnet(q); ok {
		return "Magnet"
	}
	if u, err := url.Parse(q); err == nil && (u.Scheme == "https" || u.Scheme == "http") {
		return strings.ToUpper(u.Scheme)
	}
	return "File"
}
