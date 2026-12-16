package catalog

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/net/html/charset"
)

var (
	magnetPattern = regexp.MustCompile(`(?i)magnet:\?[^\s"'<>]+`)
	sizePattern   = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?)\s*([kmgt]?)i?b$`)
)

func feedSize(value string) int64 {
	s := strings.TrimSpace(value)
	part := sizePattern.FindStringSubmatch(s)
	if len(part) == 0 {
		return size(s)
	}
	n, _ := strconv.ParseFloat(part[1], 64)
	switch strings.ToLower(part[2]) {
	case "k":
		n *= 1 << 10
	case "m":
		n *= 1 << 20
	case "g":
		n *= 1 << 30
	case "t":
		n *= 1 << 40
	}
	if n > 1<<60 {
		return 0
	}
	return int64(n)
}

type feedEntry struct {
	title, hash, magnet, link string
	size                      int64
	seeds                     int
	adult                     bool
}

func (e *feedEntry) field(key, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	e.adult = e.adult || adultField(key, value)
	if e.magnet == "" && strings.Contains(strings.ToLower(value), "magnet:?") {
		if m := magnetPattern.FindString(value); m != "" && len(m) <= 32<<10 {
			e.magnet = html.UnescapeString(m)
		}
	}
	switch strings.ToLower(key) {
	case "title":
		e.title = html.UnescapeString(value)
	case "seeders", "seeds":
		e.seeds = count(value)
	case "size", "length":
		e.size = feedSize(value)
	case "hash", "infohash", "info_hash", "info-hash":
		e.hash = value
	}
}

func (e *feedEntry) element(el xml.StartElement, allowFiles bool) {
	var name, value, link, kind, rel string
	for _, a := range el.Attr {
		e.field(a.Name.Local, a.Value)
		if strings.EqualFold(el.Name.Local, "category") && (a.Name.Local == "term" || a.Name.Local == "label") {
			e.field("category", a.Value)
		}
		switch strings.ToLower(a.Name.Local) {
		case "name":
			name = a.Value
		case "value":
			value = a.Value
		case "url", "href":
			link = a.Value
		case "type":
			kind = strings.ToLower(a.Value)
		case "rel":
			rel = strings.ToLower(a.Value)
		}
	}
	if name != "" {
		e.field(name, value)
	}
	// Only a configured feed may explicitly offer an HTTP file enclosure.
	// A details page or a .torrent document isn't the downloadable payload.
	if allowFiles && (strings.EqualFold(el.Name.Local, "enclosure") || rel == "enclosure") && !strings.Contains(kind, "bittorrent") {
		if u, err := url.Parse(link); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && !strings.HasSuffix(strings.ToLower(u.Path), ".torrent") {
			e.link = link
		}
	}
}

func parseFeed(data []byte, allowFiles bool) ([]Result, int, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = charset.NewReaderLabel
	d.Entity = xml.HTMLEntity
	var rows []Result
	var entry *feedEntry
	var current string
	items, depth := 0, 0
	valid := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, errors.New("invalid RSS or Atom XML")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			current = strings.ToLower(t.Name.Local)
			if current == "rss" || current == "feed" || current == "rdf" {
				valid = true
			}
			if entry == nil && (current == "item" || current == "entry") {
				entry = &feedEntry{seeds: -1}
			}
			if entry != nil {
				depth++
				entry.element(t, allowFiles)
			}
		case xml.CharData:
			if entry != nil {
				entry.field(current, string(t))
			}
		case xml.EndElement:
			if entry == nil {
				continue
			}
			depth--
			current = ""
			if depth != 0 {
				continue
			}
			items++
			if len(entry.title) <= 4096 {
				row := Result{Title: entry.title, Size: entry.size, Seeds: entry.seeds, adult: entry.adult}
				switch {
				case entry.magnet != "" || entry.hash != "":
					addMagnet(&rows, cmp.Or(entry.magnet, entry.hash), row)
				case entry.link != "" && len(entry.link) <= 32<<10:
					row.Title, row.Link = Clean(cmp.Or(entry.title, "Download")), entry.link
					rows = append(rows, row)
				}
			}
			if len(rows) >= maxRows {
				return rows, items, nil
			}
			entry = nil
		}
	}
	if !valid {
		return nil, 0, errors.New("expected an RSS or Atom feed")
	}
	return rows, items, nil
}

func (s *searcher) feed(ctx context.Context, endpoint string, allowFiles bool) ([]Result, int, error) {
	data, err := s.get(ctx, endpoint)
	if err != nil {
		return nil, 0, err
	}
	return parseFeed(data, allowFiles)
}
func (s *searcher) fitgirl(ctx context.Context, q string) ([]Result, error) {
	const base = "https://fitgirl-repacks.site/"
	endpoint, sep := base+"feed/", "?"
	if q != "" {
		endpoint, sep = base+"?s="+url.QueryEscape(q)+"&feed=rss2&orderby=relevance", "&"
	}
	rows, n, err := s.feed(ctx, endpoint, false)
	if err != nil || n < 10 {
		return rows, err
	}
	var more [2][]Result
	var wg sync.WaitGroup
	for i := range more {
		wg.Go(func() { more[i], _, _ = s.feed(ctx, endpoint+sep+"paged="+strconv.Itoa(i+2), false) })
	}
	wg.Wait()
	for _, page := range more {
		rows = append(rows, page...)
	}
	return rows, nil
}
