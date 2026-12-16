package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fixture func(*http.Request) (int, string)

func (f fixture) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := f(r)
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Request: r, Header: http.Header{}}, nil
}

func TestSourceContracts(t *testing.T) {
	settings, err := Load(t.TempDir())
	if err != nil || settings.EnabledCount() != 7 {
		t.Fatalf("defaults: %v, %v", settings, err)
	}
	var hosts atomic.Int32
	t.Setenv("GOSYNC_BITTORRENTED_COOKIE", "account=test")
	hash := strings.Repeat("a", 40)
	b := strings.Repeat("b", 40)
	client := fixture(func(req *http.Request) (int, string) {
		hosts.Add(1)
		u := req.URL
		search := u.Query()
		if u.Host != "bittorrented.com" && req.Header.Get("Cookie") != "" {
			t.Errorf("credentials sent to %s", u.Host)
		}
		switch u.Host {
		case "fitgirl-repacks.site":
			if search.Get("s") != "Nature & Sea" || search.Get("feed") != "rss2" {
				t.Error("missing search parameters")
			}
			return 200, fmt.Sprintf(`<rss><channel><item><title>Ocean &amp; Forest</title><description><![CDATA[<a href="magnet:?xt=urn:btih:%s&amp;dn=Test">get</a>]]></description></item></channel></rss>`, hash)
		case "nyaa.si":
			return 200, fmt.Sprintf(`<rss xmlns:n="urn:nyaa"><channel><item><title>Nature</title><n:infoHash>%s</n:infoHash><n:size>1.5 GiB</n:size><n:seeders>9</n:seeders></item></channel></rss>`, hash)
		case "subsplease.org":
			if search.Get("f") != "search" || search.Get("s") != "Nature & Sea" {
				t.Error("missing series query")
			}
			return 200, fmt.Sprintf(`{"x":{"show":"Water","episode":"02","downloads":[{"res":720,"magnet":"magnet:?xt=urn:btih:%s"},{"res":"1080","magnet":"magnet:?xt=urn:btih:%s&xl=510"}]}}`, b, hash)
		case "yts.mx":
			return 503, ""
		case "yts.am":
			if search.Get("query_term") != "Nature & Sea" {
				t.Error("missing movie query")
			}
			return 200, fmt.Sprintf(`{"data":{"movies":[{"title_long":"Sea (2026)","torrents":[{"quality":"1080p","type":"web","seeds":0,"size_bytes":710,"hash":"%s"}]}]}}`, hash)
		case "apibay.org":
			if !search.Has("cat") {
				return 200, `[{"id":"0"}]`
			}
			if search.Get("cat") != "0" || search.Get("q") != "Nature & Sea" {
				t.Error("expected an unrestricted search")
			}
			return 200, fmt.Sprintf(`[{"name":"Nature TV","category":"208","info_hash":"%s","seeders":"3","size":"790"},{"name":"wrong category","category":"400","info_hash":"%s"}]`, hash, b)
		case "bittorrented.com":
			if search.Has("type") || search.Get("q") != "Nature & Sea" || req.Header.Get("Cookie") != "account=test" {
				t.Error("wrong index request")
			}
			return 200, fmt.Sprintf(`{"results":[{"torrent_name":"Nature Video","torrent_infohash":"%s","torrent_total_size":615,"torrent_seeders":null},{"torrent_infohash":"invalid"}]}`, hash)
		case "eztvx.to":
			if search.Get("imdb_id") == "123" {
				return 200, fmt.Sprintf(`{"torrents":[{"title":"Nature & Sea 2","hash":"%s","seeds":"4"}]}`, b)
			}
			return 200, fmt.Sprintf(`{"torrents":[{"title":"Nature & Sea 1","hash":"%s","imdb_id":"123","seeds":12,"size_bytes":"900"},{"title":"Other","hash":"%s"}]}`, hash, b)
		default:
			t.Errorf("unexpected host %q", u.Host)
			return 404, ""
		}
	})
	s := searcher{client: &http.Client{Transport: client}}
	want := map[string]struct {
		title string
		size  int64
		seeds int
	}{
		"FitGirl": {"Ocean & Forest", 0, -1}, "Nyaa": {"Nature", 1610612736, 9}, "SubsPlease": {"Water - 02 [1080p]", 510, -1},
		"YTS": {"Sea (2026) [1080p web]", 710, 0}, "The Pirate Bay": {"Nature TV", 790, 3}, "BitTorrented": {"Nature Video", 615, -1}, "EZTV": {"Nature & Sea 1", 900, 12},
	}
	var all []Result
	for b := range s.search(t.Context(), settings, " Nature & Sea ") {
		expected := 1
		if b.Provider == "EZTV" || b.Provider == "The Pirate Bay" || b.Provider == "SubsPlease" {
			expected = 2
		}
		if b.Err != nil || len(b.Results) != expected {
			t.Errorf("%s: %+v", b.Provider, b)
			continue
		}
		r := b.Results[0]
		if b.Provider == "SubsPlease" && b.Results[1].Title != "Water - 02 [720p]" {
			t.Error("distinct resolution missing", b.Results)
		}
		w, ok := want[b.Provider]
		if !ok || r.Provider != b.Provider || r.Title != w.title || r.Seeds != w.seeds || r.Size != w.size || r.Hash != hash || InfoHash(r.Link) != hash {
			t.Errorf("%s: %+v", b.Provider, r)
		}
		delete(want, b.Provider)
		all = append(all, b.Results...)
	}
	if len(want) != 0 || hosts.Load() != 10 {
		t.Errorf("missing %v, calls %d", want, hosts.Load())
	}
	merged := Merge(all, BySeeds)
	if len(merged) != 2 || merged[0].Seeds != 12 || len(merged[0].Categories) != 4 {
		t.Fatalf("did not deduplicate by hash: %+v", merged)
	}
}

func TestUnrestrictedSearchAndBrowse(t *testing.T) {
	settings, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range settings.Providers {
		settings.Disabled[p.Name] = p.Name != "The Pirate Bay"
	}
	s := searcher{client: &http.Client{Transport: fixture(func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/q.php":
			if r.URL.Query().Get("q") != "archive" || r.URL.Query().Has("cat") {
				t.Error("search requested a category")
			}
		case "/precompiled/data_top100_all.json":
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
		return 200, `[
			{"id":1,"name":"Unknown","category":999,"info_hash":"1111111111111111111111111111111111111111"},
			{"id":2,"name":"Missing","info_hash":"2222222222222222222222222222222222222222"},
			{"id":3,"name":"Music","category":"101","info_hash":"3333333333333333333333333333333333333333"},
			{"id":4,"name":"Game","category":"401","info_hash":"4444444444444444444444444444444444444444"},
			{"id":5,"name":"Movie","category":207,"info_hash":"5555555555555555555555555555555555555555"},
			{"id":6,"name":"TV show","category":"208","info_hash":"6666666666666666666666666666666666666666"},
			{"id":7,"name":"Adult category","category":"501","info_hash":"7777777777777777777777777777777777777777"},
			{"id":8,"name":"Invalid","category":"208","info_hash":"bad"},
			{"id":"0","name":"No results","info_hash":"8888888888888888888888888888888888888888"}
		]`
	})}}
	for _, query := range []string{"archive", ""} {
		b := <-s.search(t.Context(), settings, query)
		want := map[string]string{"Unknown": "", "Missing": "", "Music": "", "Game": "Games", "Movie": "Movies", "TV show": "TV", "Adult category": ""}
		if b.Err != nil || len(b.Results) != len(want) {
			t.Fatalf("query %q: %+v", query, b)
		}
		for _, row := range b.Results {
			if label, ok := want[row.Title]; !ok || strings.Join(row.Categories, ",") != label {
				t.Errorf("wrong label for %q: %v", row.Title, row.Categories)
			}
			delete(want, row.Title)
		}
		safe := settings
		safe.SFWOnly = true
		b = <-s.search(t.Context(), safe, query)
		if b.Err != nil || len(b.Results) != 6 || slices.ContainsFunc(b.Results, func(r Result) bool { return r.Title == "Adult category" }) {
			t.Fatalf("SFW only, query %q: %+v", query, b)
		}
	}
}

func TestFeedPreferencesAndFailureIsolation(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "indexers.json"), []byte(`{"indexers":[{"name":"Private","url":"https://feed.test?q={query}&key=secret","categories":["movies"]},{"name":"Offline","url":"https://bad.test?q={query}&key=secret"}]}`), 0600)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	disabled := map[string]bool{}
	for _, p := range builtins {
		disabled[p.Name] = true
	}
	if err = cfg.Apply(disabled, false); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(dir)
	if err != nil || cfg.EnabledCount() != 2 {
		t.Fatal("preferences not restored")
	}
	good := strings.Repeat("d", 40)
	s := searcher{client: &http.Client{Transport: fixture(func(r *http.Request) (int, string) {
		if r.URL.Query().Get("q") != "one & two" {
			t.Error("bad query encoding")
		}
		switch r.URL.Host {
		case "bad.test":
			return 401, "secret"
		case "feed.test":
			return 200, fmt.Sprintf(`<feed xmlns="http://www.w3.org/2005/Atom"><entry><title>Episodes</title><x:attr name="seeders" value="10"/><link href="magnet:?xt=urn:btih:%s&amp;xl=80"/></entry><entry><title>Dataset</title><link rel="enclosure" href="https://cdn.test/set.zip" length="456"/></entry><entry><link rel="enclosure" href="https://cdn.test/ignored.torrent" /></entry><entry><link href="https://feed.test/page"/></entry></feed>`, good)
		default:
			t.Errorf("disabled source queried: %s", r.URL.Host)
			return 500, ""
		}
	})}}
	seen := 0
	for b := range s.search(t.Context(), cfg, "one & two") {
		seen++
		if b.Provider == "Offline" {
			if b.Err == nil || strings.Contains(b.Err.Error(), "secret") {
				t.Fatal("no failure or leaked feed secret")
			}
		} else if b.Err != nil || len(b.Results) != 2 || b.Results[0].Seeds != 10 || b.Results[0].Size != 80 || b.Results[1].Size != 456 || b.Results[1].Seeds != -1 || !slices.Equal(b.Results[1].Categories, []string{"Movies"}) {
			t.Fatalf("bad feed: %+v", b)
		}
	}
	if seen != 2 {
		t.Errorf("got %d batches", seen)
	}
	for _, p := range cfg.Providers {
		cfg.Disabled[p.Name] = true
	}
	if _, ok := <-s.search(t.Context(), cfg, ""); ok {
		t.Error("all-disabled search returned data")
	}
}

func TestSearchStreamsAndCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	settings := Settings{Providers: []Provider{{Name: "Slow", URL: "https://slow.test"}, {Name: "Fast", URL: "https://fast.test"}}}
	s := searcher{client: &http.Client{Transport: fixture(func(r *http.Request) (int, string) {
		if r.URL.Host == "slow.test" {
			<-r.Context().Done()
		}
		return 200, "<rss><channel/></rss>"
	})}}
	batches := s.search(ctx, settings, "")
	select {
	case batch := <-batches:
		if batch.Provider != "Fast" || batch.Err != nil {
			t.Fatal(batch)
		}
	case <-time.After(time.Second):
		t.Fatal("slow provider delayed the first result")
	}
	cancel()
	select {
	case _, ok := <-batches:
		if ok {
			t.Error("canceled batch delivered")
		}
	case <-time.After(time.Second):
		t.Fatal("request outlived cancellation")
	}
}

func TestMagnetForms(t *testing.T) {
	for _, input := range []string{"magnet:?xt=%ZZ", "https://bad%zz/private?key=secret", "file:///tmp/a", "~/Downloads/a", "ftp://host/file", "http:/missing"} {
		if !Direct(input) {
			t.Errorf("address could be sent to search providers: %q", input)
		}
	}
	for _, q := range []string{"field recordings", "Season 4: Part 1", "video"} {
		if Direct(q) {
			t.Errorf("search query treated as address: %q", q)
		}
	}
	for input, want := range map[string]string{
		strings.Repeat("A", 40): strings.Repeat("a", 40),
		strings.Repeat("7", 32): strings.Repeat("f", 40),
		strings.Repeat("B", 64): strings.Repeat("b", 64),
		"magnet:?xt=urn:btih:" + strings.Repeat("e", 40) + "&dn=Ocean": strings.Repeat("e", 40),
	} {
		link, ok := Magnet(input)
		if !ok || InfoHash(link) != want {
			t.Errorf("bad link %q from %q", link, input)
		}
	}
	for _, input := range []string{"series 123", "magnet:?dn=incomplete", strings.Repeat("g", 40)} {
		if _, ok := Magnet(input); ok {
			t.Errorf("accepted %s", input)
		}
	}
	if _, _, err := parseFeed([]byte("<html>login</html>"), true); err == nil || errors.Is(err, io.EOF) {
		t.Error("login page read as an empty feed")
	}
}
