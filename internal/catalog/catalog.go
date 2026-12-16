// Package catalog aggregates independent search providers for GoSync.
package catalog

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/TypeTerrors/go_sync/internal/statefile"
)

var Categories = []string{"All", "Games", "Movies", "TV", "Anime"}

type Provider struct {
	Name       string   `json:"name"`
	Categories []string `json:"categories"`
	URL        string   `json:"url,omitempty"`
}

var builtins = []Provider{
	{Name: "FitGirl", Categories: []string{"Games"}},
	{Name: "YTS", Categories: []string{"Movies"}},
	{Name: "The Pirate Bay", Categories: []string{}},
	{Name: "BitTorrented", Categories: []string{}},
	{Name: "EZTV", Categories: []string{"TV"}},
	{Name: "Nyaa", Categories: []string{"Anime"}},
	{Name: "SubsPlease", Categories: []string{"Anime"}},
}

type Settings struct {
	Providers []Provider
	Disabled  map[string]bool
	SFWOnly   bool
	path      string
}

// Keep sources.json readable by older clients. Clean strips control characters
// from provider names, so this preference cannot collide with a real source.
const sfwKey = "\x00sfw_only"

// Separate preferences from user-authored feeds so toggling a source never
// rewrites feed URLs or their private keys.
func Load(dir string) (Settings, error) {
	s := Settings{Providers: slices.Clone(builtins), Disabled: map[string]bool{}, path: filepath.Join(dir, "sources.json")}
	if data, err := os.ReadFile(s.path); err == nil {
		if err = json.Unmarshal(data, &s.Disabled); err != nil {
			return s, fmt.Errorf("read sources.json: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return s, err
	}
	if s.Disabled == nil {
		s.Disabled = map[string]bool{}
	}
	s.SFWOnly = s.Disabled[sfwKey]
	delete(s.Disabled, sfwKey)
	data, err := os.ReadFile(filepath.Join(dir, "indexers.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var config struct {
		Indexers []Provider `json:"indexers"`
	}
	if err = json.Unmarshal(data, &config); err != nil {
		return s, fmt.Errorf("read indexers.json: %w", err)
	}
	if len(config.Indexers) > 32 {
		return s, errors.New("up to 32 custom indexers are supported")
	}
	for i, p := range config.Indexers {
		u, err := url.Parse(p.URL)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || !strings.Contains(p.URL, "{query}") {
			return s, fmt.Errorf("indexer %d requires an HTTP(S) URL with {query}", i+1)
		}
		p.Name = Clean(p.Name)
		if p.Name == "" || len(p.Name) > 64 || slices.ContainsFunc(s.Providers, func(other Provider) bool { return strings.EqualFold(p.Name, other.Name) }) {
			return s, fmt.Errorf("indexer %d requires a unique name up to 64 bytes", i+1)
		}
		// A feed's own labels need not match one of GoSync's tabs.
		labels := p.Categories[:0]
		for _, cat := range p.Categories {
			cat = Clean(cat)
			if cat == "" || strings.EqualFold(cat, "All") {
				continue
			}
			if k := slices.IndexFunc(Categories, func(name string) bool { return strings.EqualFold(name, cat) }); k >= 0 {
				cat = Categories[k]
			}
			labels = append(labels, cat)
		}
		p.Categories = labels
		s.Providers = append(s.Providers, p)
	}
	return s, nil
}

func (s *Settings) Apply(disabled map[string]bool, sfwOnly bool) error {
	record := make(map[string]bool, len(disabled)+1)
	maps.Copy(record, disabled)
	if sfwOnly {
		record[sfwKey] = true
	}
	if err := statefile.Write(s.path, record); err != nil {
		return err
	}
	s.Disabled, s.SFWOnly = disabled, sfwOnly
	return nil
}

type Result struct {
	Title      string   `json:"title"`
	Provider   string   `json:"provider"`
	Categories []string `json:"categories"`
	Link       string   `json:"link"`
	Size       int64    `json:"size"`
	// Negative means unknown. Zero is a reported count.
	Seeds int    `json:"seeds"`
	Hash  string `json:"info_hash,omitempty"`
	adult bool
}

func (r Result) ID() string { return cmp.Or(r.Hash, r.Link) }

func Clean(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) || unicode.In(r, unicode.Cf) }), " ")
}

type Sort int

const (
	BySeeds Sort = iota
	BySize
	ByTitle
)

func (s Sort) Label() string {
	return [...]string{"Seeds ↓", "Size ↓", "Title ↑"}[s]
}

// Merge keeps one entry per content identity and retains categories across
// duplicate providers, including results without a known seed count.
func Merge(results []Result, order Sort) []Result {
	merged := make([]Result, 0, len(results))
	seen := map[string]int{}
	for _, r := range results {
		if i, ok := seen[r.ID()]; ok {
			old := merged[i]
			if old.Seeds > r.Seeds || (old.Seeds == r.Seeds && old.Provider < r.Provider) {
				r, old = old, r
			}
			r.Categories = slices.Clone(r.Categories)
			r.adult = r.adult || old.adult
			for _, cat := range old.Categories {
				if !slices.Contains(r.Categories, cat) {
					r.Categories = append(r.Categories, cat)
				}
			}
			if r.Size <= 0 {
				r.Size = old.Size
			}
			r.Link = extraTrackers(r.Link, old.Link)
			merged[i] = r
		} else {
			seen[r.ID()] = len(merged)
			merged = append(merged, r)
		}
	}
	slices.SortFunc(merged, func(a, b Result) int {
		switch order {
		case BySeeds:
			if c := cmp.Compare(b.Seeds, a.Seeds); c != 0 {
				return c
			}
		case BySize:
			if c := cmp.Compare(b.Size, a.Size); c != 0 {
				return c
			}
		}
		return cmp.Or(strings.Compare(a.Title, b.Title), strings.Compare(a.ID(), b.ID()))
	})
	return merged
}
