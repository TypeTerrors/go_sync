package catalog

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent/metainfo"
)

const (
	maxResponse = 8 << 20
	maxRows     = 200
)

type searcher struct {
	client    *http.Client
	mu        sync.Mutex
	episodes  []episode
	refreshed time.Time
}

var online = &searcher{client: &http.Client{
	Timeout: 6 * time.Second,
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 {
			return errors.New("too many redirects")
		}
		if via[0].URL.Scheme == "https" && r.URL.Scheme != "https" {
			return errors.New("insecure redirect")
		}
		r.Header.Del("Referer")
		r.Header.Del("Cookie")
		return nil
	},
}}

// Search returns one batch per enabled source, fastest first. Use Batch.AppendTo
// to apply late content labels to earlier matches for the same file.
func Search(ctx context.Context, settings Settings, query string) <-chan Batch {
	return online.search(ctx, settings, query)
}

func (s *searcher) search(ctx context.Context, settings Settings, query string) <-chan Batch {
	out := make(chan Batch, settings.EnabledCount())
	var wg sync.WaitGroup
	var sfwMu sync.Mutex
	hidden := make(map[string]bool)
	for _, p := range settings.Providers {
		if settings.Disabled[p.Name] {
			continue
		}
		wg.Go(func() {
			child, cancel := context.WithTimeout(ctx, 18*time.Second)
			defer cancel()
			results, err := s.fetch(child, p, strings.TrimSpace(query))
			for i := range results {
				r := &results[i]
				r.Provider = p.Name
				if len(r.Categories) == 0 {
					r.Categories = p.Categories
				}
				if settings.SFWOnly {
					r.adult = r.adult || adultTitle(r.Title) || slices.ContainsFunc(r.Categories, adultLabel)
				}
			}
			batch := Batch{Provider: p.Name, Results: Merge(results, BySeeds), Err: err}
			if settings.SFWOnly {
				// Publish in the same order as updates to the per-query exclusion set.
				// The channel has room for every provider, even after cancellation.
				sfwMu.Lock()
				defer sfwMu.Unlock()
				batch.filterSFW(hidden)
			}
			if ctx.Err() == nil {
				batch.Results = batch.Results[:min(len(batch.Results), maxRows)]
				out <- batch
			}
		})
	}
	go func() { wg.Wait(); close(out) }()
	return out
}

func (s *searcher) get(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("invalid source URL")
	}
	req.Header.Set("User-Agent", "GoSync/1.0 (+https://github.com/TypeTerrors/go_sync)")
	if req.URL.Scheme == "https" && req.URL.Host == "bittorrented.com" && req.URL.Path == "/api/search/torrents" {
		if cookie := os.Getenv("GOSYNC_BITTORRENTED_COOKIE"); cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
	}
	req.Header.Set("Accept", "application/json, application/rss+xml, application/atom+xml, application/xml, text/xml, */*;q=0.1")
	res, err := s.client.Do(req)
	if err != nil {
		// Indexers may embed an API key in their URL.
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("request timed out")
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("source unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("sign-in required")
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return nil, errors.New("incomplete source response")
	}
	if len(data) > maxResponse {
		return nil, errors.New("source response exceeds 8 MiB")
	}
	return data, nil
}

func (s *searcher) json(ctx context.Context, endpoint string, dst any) error {
	data, err := s.get(ctx, endpoint)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, dst) != nil {
		return errors.New("invalid JSON from source")
	}
	return nil
}

func (s *searcher) fetch(ctx context.Context, p Provider, q string) ([]Result, error) {
	if p.URL != "" {
		endpoint := strings.ReplaceAll(p.URL, "{query}", url.QueryEscape(q))
		rows, _, err := s.feed(ctx, endpoint, true)
		return rows, err
	}
	switch p.Name {
	case "FitGirl":
		return s.fitgirl(ctx, q)
	case "YTS":
		return s.yts(ctx, q)
	case "The Pirate Bay":
		return s.pirateBay(ctx, q)
	case "BitTorrented":
		return s.bittorrented(ctx, q)
	case "EZTV":
		return s.eztv(ctx, q)
	case "Nyaa":
		rows, _, err := s.feed(ctx, "https://nyaa.si/?page=rss&c=0_0&f=0&q="+url.QueryEscape(q), false)
		return rows, err
	case "SubsPlease":
		return s.subsPlease(ctx, q)
	}
	return nil, errors.New("unknown source")
}

func count(s string) int {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
	if err != nil || n < 0 {
		return -1
	}
	return int(n)
}

func size(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func (r *Result) setMagnet(input string) bool {
	link, ok := Magnet(input)
	if !ok || len(link) > 32<<10 {
		return false
	}
	m, err := metainfo.ParseMagnetV2Uri(link)
	if err != nil {
		return false
	}
	if m.InfoHash.Ok {
		r.Hash = m.InfoHash.Value.HexString()
	} else {
		r.Hash = hex.EncodeToString(m.V2InfoHash.Value[:])
	}
	if strings.Trim(r.Hash, "0") == "" {
		return false
	}
	r.Title = Clean(cmp.Or(r.Title, m.DisplayName, r.Hash))
	if m.DisplayName != "" && m.DisplayName != r.Title {
		r.adult = r.adult || adultTitle(m.DisplayName)
	}
	if r.Size == 0 {
		r.Size = size(m.Params.Get("xl"))
	}
	if m.DisplayName == "" && len(r.Title) <= 1024 {
		m.DisplayName = r.Title
	}
	r.Link = m.String()
	return len(r.Link) <= 32<<10
}

func addMagnet(results *[]Result, input string, r Result) {
	if len(*results) < 1000 && len(r.Title) <= 4096 && r.setMagnet(input) {
		*results = append(*results, r)
	}
}

// Keep alternate announce URLs when two sources describe the same content.
func extraTrackers(a, b string) string {
	if a == b || !strings.HasPrefix(a, "magnet:") || !strings.HasPrefix(b, "magnet:") {
		return a
	}
	ma, err := metainfo.ParseMagnetV2Uri(a)
	if err != nil {
		return a
	}
	mb, err := metainfo.ParseMagnetV2Uri(b)
	if err != nil {
		return a
	}
	for _, tr := range mb.Trackers {
		if len(ma.Trackers) < 64 && !slices.Contains(ma.Trackers, tr) {
			ma.Trackers = append(ma.Trackers, tr)
		}
	}
	if link := ma.String(); len(link) <= 32<<10 {
		return link
	}
	return a
}
