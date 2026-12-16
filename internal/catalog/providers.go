package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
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
					Genres   json.RawMessage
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
			adult := adultLabels(m.Genres)
			for _, v := range m.Torrents {
				name := cmp.Or(m.Long, m.Title, v.Hash)
				if tag := strings.TrimSpace(v.Quality + " " + v.Type); tag != "" {
					name += " [" + tag + "]"
				}
				addMagnet(&rows, v.Hash, Result{Title: name, Size: v.Size.size(), Seeds: v.Seeds.count(), adult: adult})
			}
		}
		return rows, nil
	}
	return nil, last
}

func (s *searcher) bittorrented(ctx context.Context, q string) ([]Result, error) {
	if q == "" {
		return nil, nil
	}
	var reply struct {
		Results []struct {
			Hash        string          `json:"torrent_infohash"`
			Name        string          `json:"torrent_name"`
			Size        decimal         `json:"torrent_total_size"`
			Seeds       decimal         `json:"torrent_seeders"`
			Type        json.RawMessage `json:"torrent_type"`
			Category    json.RawMessage `json:"torrent_category"`
			NSFW, Adult json.RawMessage
		}
	}
	endpoint := "https://bittorrented.com/api/search/torrents?limit=50&sortBy=seeders&sortOrder=desc&q=" + url.QueryEscape(q)
	if err := s.json(ctx, endpoint, &reply); err != nil {
		return nil, err
	}
	var rows []Result
	for _, t := range reply.Results {
		addMagnet(&rows, t.Hash, Result{
			Title: t.Name, Size: t.Size.size(), Seeds: t.Seeds.count(),
			adult: adultLabels(t.Type) || adultLabels(t.Category) || flagged(string(t.NSFW)) || flagged(string(t.Adult)),
		})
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
	endpoint := base + "precompiled/data_top100_all.json"
	if q != "" {
		endpoint = base + "q.php?q=" + url.QueryEscape(q)
	}
	var items []item
	if err := s.json(ctx, endpoint, &items); err != nil {
		return nil, err
	}
	if q != "" && len(items) == 1 && items[0].ID == "0" {
		items = nil
		if err := s.json(ctx, endpoint+"&cat=0", &items); err != nil {
			return nil, err
		}
	}
	var rows []Result
	for _, it := range items {
		if it.ID == "0" {
			continue
		}
		// Categories are hints for the optional tabs, never admission criteria.
		row := Result{Title: it.Name, Size: it.Size.size(), Seeds: it.Seeders.count()}
		code := it.Category.count()
		switch {
		case slices.Contains([]int{201, 202, 207, 209, 211}, code):
			row.Categories = []string{"Movies"}
		case slices.Contains([]int{205, 208, 212}, code):
			row.Categories = []string{"TV"}
		case code >= 400 && code < 500:
			row.Categories = []string{"Games"}
		case code >= 500 && code < 600:
			row.adult = true
		case code < 0:
			row.adult = adultLabel(string(it.Category))
		}
		addMagnet(&rows, it.Hash, row)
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
		for _, d := range ep.Downloads {
			if d.Magnet == "" {
				continue
			}
			name := title
			if d.Res != "" {
				name += " [" + string(d.Res) + "p]"
			}
			addMagnet(&rows, d.Magnet, Result{Title: name, Seeds: -1})
		}
	}
	return rows, nil
}
