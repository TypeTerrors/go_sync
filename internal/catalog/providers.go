package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Several APIs send counts as either quoted decimal strings or numbers.
// A missing or malformed count is unknown and zero stays a real count.
type decimal string

func (n *decimal) UnmarshalJSON(b []byte) error {
	*n = decimal(strings.Trim(string(b), "\""))
	return nil
}
func (n decimal) count() int  { return count(string(n)) }
func (n decimal) size() int64 { return size(string(n)) }

func (s *searcher) yts(ctx context.Context, q string) ([]Result, error) {
	params := url.Values{"limit": {"50"}}
	if q == "" {
		params.Set("sort_by", "date_added")
	} else {
		params.Set("query_term", q)
	}
	var last error
	for _, host := range []string{"yts.mx", "yts.am", "yts.rs"} {
		var reply struct {
			Data struct {
				Movies []struct {
					Title    string
					Long     string `json:"title_long"`
					Torrents []struct {
						Hash, Quality, Type string
						Size                decimal `json:"size_bytes"`
						Seeds               decimal
					}
				}
			}
		}
		last = s.json(ctx, "https://"+host+"/api/v2/list_movies.json?"+params.Encode(), &reply)
		if last != nil {
			continue
		}
		var rows []Result
		for _, m := range reply.Data.Movies {
			for _, v := range m.Torrents {
				name := cmp.Or(m.Long, m.Title, v.Hash)
				if tag := strings.TrimSpace(v.Quality + " " + v.Type); tag != "" {
					name += " [" + tag + "]"
				}
				addMagnet(&rows, name, v.Hash, v.Size.size(), v.Seeds.count())
			}
		}
		return rows, nil
	}
	return nil, last
}

func (s *searcher) bittorrented(ctx context.Context, q string) ([]Result, error) {
	if utf8.RuneCountInString(q) < 3 {
		return nil, nil
	}
	var reply struct {
		Results []struct {
			Hash  string  `json:"torrent_infohash"`
			Name  string  `json:"torrent_name"`
			Size  decimal `json:"torrent_total_size"`
			Seeds decimal `json:"torrent_seeders"`
		}
	}
	endpoint := "https://bittorrented.com/api/search/torrents?type=video&limit=50&sortBy=seeders&sortOrder=desc&q=" + url.QueryEscape(q)
	if err := s.json(ctx, endpoint, &reply); err != nil {
		return nil, err
	}
	var rows []Result
	for _, t := range reply.Results {
		addMagnet(&rows, t.Name, t.Hash, t.Size.size(), t.Seeds.count())
	}
	return rows, nil
}

func (s *searcher) pirateBay(ctx context.Context, q string) ([]Result, error) {
	const base = "https://apibay.org/"
	type item struct {
		ID, Category, Size, Seeders decimal
		Name                        string
		Hash                        string `json:"info_hash"`
	}
	var rows []Result
	if q == "" {
		var firstErr error
		for i, category := range []string{"Movies", "TV"} {
			endpoint := base + "precompiled/data_top100_" + []string{"207", "208"}[i] + ".json"
			var items []item
			if err := s.json(ctx, endpoint, &items); err != nil {
				firstErr = err
				continue
			}
			for _, it := range items {
				if it.ID != "0" {
					addMagnet(&rows, it.Name, it.Hash, it.Size.size(), it.Seeders.count(), category)
				}
			}
		}
		return rows, firstErr
	}
	var items []item
	endpoint := base + "q.php?q=" + url.QueryEscape(q)
	if err := s.json(ctx, endpoint, &items); err != nil {
		return nil, err
	}
	if len(items) == 1 && items[0].ID == "0" {
		items = nil
		if err := s.json(ctx, endpoint+"&cat=0", &items); err != nil {
			return nil, err
		}
	}
	for _, it := range items {
		if it.ID == "0" {
			continue
		}
		var category string
		switch it.Category {
		case "201", "202", "207", "209":
			category = "Movies"
		case "205", "208":
			category = "TV"
		default:
			continue
		}
		addMagnet(&rows, it.Name, it.Hash, it.Size.size(), it.Seeders.count(), category)
	}
	return rows, nil
}

func (s *searcher) subsPlease(ctx context.Context, q string) ([]Result, error) {
	params := url.Values{"tz": {"UTC"}}
	if q == "" {
		params.Set("f", "latest")
	} else {
		params.Set("f", "search")
		params.Set("s", q)
	}
	data, err := s.get(ctx, "https://subsplease.org/api/?"+params.Encode())
	if err != nil {
		return nil, err
	}
	// The no-match response is [] instead of the usual object keyed by episode.
	if strings.TrimSpace(string(data)) == "[]" {
		return nil, nil
	}
	var reply map[string]struct {
		Show      string
		Episode   decimal
		Downloads []struct {
			Res    decimal
			Magnet string
		}
	}
	if err = json.Unmarshal(data, &reply); err != nil {
		return nil, err
	}
	var rows []Result
	for _, ep := range reply {
		title := ep.Show
		if ep.Episode != "" {
			title += " - " + string(ep.Episode)
		}
		preferred := -1
		score := 0
		for i, d := range ep.Downloads {
			if d.Magnet == "" {
				continue
			}
			rank := 1
			switch d.Res {
			case "1080":
				rank = 4
			case "720":
				rank = 3
			case "480":
				rank = 2
			}
			if rank > score {
				score, preferred = rank, i
			}
		}
		if preferred >= 0 {
			d := ep.Downloads[preferred]
			if d.Res != "" {
				title += " [" + string(d.Res) + "p]"
			}
			addMagnet(&rows, title, d.Magnet, 0, -1)
		}
	}
	return rows, nil
}
