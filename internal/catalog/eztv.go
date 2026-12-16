package catalog

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type episode struct {
	Title, Filename, Hash string
	Magnet                string  `json:"magnet_url"`
	Series                decimal `json:"imdb_id"`
	Size                  decimal `json:"size_bytes"`
	Seeds                 decimal
}

func (s *searcher) episodePage(ctx context.Context, page int, id decimal) ([]episode, error) {
	endpoint := "https://eztvx.to/api/get-torrents?limit=100&page=" + strconv.Itoa(page)
	if id != "" {
		endpoint += "&imdb_id=" + url.QueryEscape(string(id))
	}
	var reply struct{ Torrents []episode }
	if err := s.json(ctx, endpoint, &reply); err != nil {
		return nil, err
	}
	return reply.Torrents[:min(len(reply.Torrents), 100)], nil
}

// EZTV supports show IDs, not text queries. Build a short-lived title index
// from recent releases, then pull older episodes of the matching shows.
func (s *searcher) recent(ctx context.Context, browse bool) ([]episode, error) {
	s.mu.Lock()
	fresh := time.Since(s.refreshed) < 5*time.Minute
	cached := s.episodes
	s.mu.Unlock()
	if fresh {
		if browse {
			return cached[:min(len(cached), 100)], nil
		}
		return cached, nil
	}
	episodes, err := s.episodePage(ctx, 1, "")
	if err != nil || browse || len(episodes) < 100 {
		return episodes, err
	}
	// A failed deeper page narrows the window without discarding good hits.
	var pages [9][]episode
	var wg sync.WaitGroup
	limit := make(chan struct{}, 3)
	for i := range pages {
		wg.Go(func() {
			select {
			case limit <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-limit }()
			pages[i], _ = s.episodePage(ctx, i+2, "")
		})
	}
	wg.Wait()
	for _, page := range pages {
		episodes = append(episodes, page...)
	}
	if ctx.Err() == nil {
		s.mu.Lock()
		s.episodes, s.refreshed = episodes, time.Now()
		s.mu.Unlock()
	}
	return episodes, nil
}

func (s *searcher) eztv(ctx context.Context, q string) ([]Result, error) {
	recent, err := s.recent(ctx, q == "")
	if err != nil {
		return nil, err
	}
	terms := strings.Fields(strings.ToLower(q))
	var ids []decimal
	var rows []Result
	collect := func(episodes []episode, findIDs bool) {
		for _, ep := range episodes {
			text := strings.ToLower(ep.Title + " " + ep.Filename)
			if slices.ContainsFunc(terms, func(token string) bool { return !strings.Contains(text, token) }) {
				continue
			}
			if findIDs && len(ids) < 2 && ep.Series.size() > 0 && !slices.Contains(ids, ep.Series) {
				ids = append(ids, ep.Series)
			}
			addMagnet(&rows, cmp.Or(ep.Magnet, ep.Hash), Result{
				Title: cmp.Or(ep.Title, ep.Filename), Size: ep.Size.size(), Seeds: ep.Seeds.count(),
			})
		}
	}
	collect(recent, q != "")
	for _, id := range ids {
		older, _ := s.episodePage(ctx, 1, id)
		collect(older, false)
	}
	rows = Merge(rows, BySeeds)
	return rows[:min(len(rows), 100)], nil
}
