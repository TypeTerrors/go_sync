package catalog

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSearchPreferencesAreOptInAndProfileLocal(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sources.json"), []byte(`{"YTS":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	config := `{"indexers":[{"name":"Local","categories":["All","Audio","tv"],"url":"https://example.test?q={query}"}]}`
	index := filepath.Join(dir, "indexers.json")
	if err := os.WriteFile(index, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	read := func(profile string) Settings {
		t.Helper()
		s, err := Load(profile)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := read(dir)
	if s.SFWOnly || !s.Disabled["YTS"] || s.EnabledCount() != 7 ||
		!slices.Equal(s.Providers[7].Categories, []string{"Audio", "TV"}) {
		t.Fatalf("unexpected defaults: %+v", s)
	}
	for _, enabled := range []bool{true, false} {
		if err := s.Apply(s.Disabled, enabled); err != nil {
			t.Fatal(err)
		}
		s = read(dir)
		if s.SFWOnly != enabled || len(s.Disabled) != 1 || !s.Disabled["YTS"] || read(t.TempDir()).SFWOnly {
			t.Fatalf("settings lost or leaked: %+v", s)
		}
	}
	if data, err := os.ReadFile(index); err != nil || string(data) != config {
		t.Fatal("saving preferences modified the indexer file")
	}
}

func TestSFWAliasCannotReappearAcrossProviders(t *testing.T) {
	for _, first := range []string{"tagged", "plain"} {
		t.Run(first, func(t *testing.T) {
			next := make(chan struct{})
			cfg := Settings{SFWOnly: true, Providers: []Provider{
				{Name: "tagged", URL: "https://tagged.test/"},
				{Name: "plain", URL: "https://plain.test/"},
			}}
			s := searcher{client: &http.Client{Transport: fixture(func(r *http.Request) (int, string) {
				if r.URL.Host != first+".test" {
					select {
					case <-next:
					case <-r.Context().Done():
						return 504, ""
					}
				}
				title := "Coastline"
				if r.URL.Host == "tagged.test" {
					title += " [NSFW]"
				}
				return 200, "<rss><item><title>" + title + "</title><infoHash>aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa</infoHash></item></rss>"
			})}}
			ch := s.search(t.Context(), cfg, "coast")
			var rows []Result
			select {
			case batch := <-ch:
				close(next)
				rows = batch.AppendTo(rows)
				if batch.Provider != first || batch.Err != nil || (len(rows) == 1) != (first == "plain") {
					t.Fatal("unexpected first response", batch)
				}
			case <-time.After(time.Second):
				close(next)
				t.Fatal("the first source waited for the second")
			}
			batch := <-ch
			if batch.Err != nil || len(batch.Results) != 0 || len(batch.AppendTo(rows)) != 0 {
				t.Fatal("a duplicate bypassed SFW", batch)
			}
			cfg.Providers = cfg.Providers[1:]
			if repeat := <-s.search(t.Context(), cfg, "coast"); len(repeat.Results) != 1 {
				t.Fatal("filter persisted beyond the query", repeat)
			}
		})
	}
}

func TestSFWFeedMetadataAndTitles(t *testing.T) {
	const feed = `<feed xmlns:torznab="urn:torznab" xmlns:itunes="urn:itunes">
		<entry><title>Essex adult education</title><link rel="enclosure" href="https://example.test/1"/></entry>
		<entry><title>Unclassified</title><category term="Audio"/><nsfw>false</nsfw><link rel="enclosure" href="https://example.test/2"/></entry>
		<entry><title>Studio_NSfW.music</title><link rel="enclosure" href="https://example.test/3"/></entry>
		<entry><title>Studio version</title><category term="Adult"/><link rel="enclosure" href="https://example.test/4"/></entry>
		<entry><title>Recording</title><itunes:explicit>yes</itunes:explicit><link rel="enclosure" href="https://example.test/5"/></entry>
		<entry><title>Archive</title><torznab:attr name="category" value="6040"/><infoHash>aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa</infoHash></entry>
		<entry><title>Sample</title><category>XXX</category><infoHash>bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb</infoHash></entry>
		<entry><title>Alias</title><link href="magnet:?xt=urn:btih:cccccccccccccccccccccccccccccccccccccccc&amp;dn=Example+18%2B"/></entry>
		<entry><title>Same hash, neutral label</title><seeders>42</seeders><infoHash>bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb</infoHash></entry>
	</feed>`
	cfg := Settings{Providers: []Provider{{Name: "Test", URL: "https://example.test?q={query}"}}}
	s := searcher{client: &http.Client{Transport: fixture(func(r *http.Request) (int, string) {
		if r.URL.RawQuery != "q=studio" {
			t.Error("SFW changed the upstream query")
		}
		return 200, feed
	})}}
	for _, tc := range []struct {
		sfw  bool
		want int
	}{{false, 8}, {true, 2}, {false, 8}} {
		cfg.SFWOnly = tc.sfw
		b := <-s.search(t.Context(), cfg, "studio")
		if b.Err != nil || len(b.Results) != tc.want {
			t.Fatalf("SFW=%t, got %+v", tc.sfw, b)
		}
		if tc.sfw && (b.Results[0].Title != "Essex adult education" || b.Results[1].Title != "Unclassified") {
			t.Errorf("wrong matches: %+v", b.Results)
		}
	}
	cfg.SFWOnly = true
	cfg.Providers[0].Categories = []string{"NSFW"}
	if b := <-s.search(t.Context(), cfg, "studio"); b.Err != nil || len(b.Results) != 0 {
		t.Fatal("ignored the custom feed label")
	}
}

func TestSFWShortQueryAndProviderLabels(t *testing.T) {
	cfg := Settings{Providers: []Provider{{Name: "BitTorrented"}}}
	s := searcher{client: &http.Client{Transport: fixture(func(r *http.Request) (int, string) {
		if r.URL.Query().Has("type") || r.URL.Query().Get("q") != "AI" {
			t.Errorf("incorrect query %s", r.URL)
		}
		return 200, `{"results":[
			{"torrent_name":"Studio","torrent_type":"audio","torrent_category":{"id":123},"torrent_infohash":"1111111111111111111111111111111111111111"},
			{"torrent_name":"Sample","nsfw":true,"torrent_infohash":"2222222222222222222222222222222222222222"},
			{"torrent_name":"Sample","torrent_type":"adult","torrent_infohash":"3333333333333333333333333333333333333333"}
		]}`
	})}}
	if b := <-s.search(t.Context(), cfg, "AI"); b.Err != nil || len(b.Results) != 3 {
		t.Fatalf("short query restricted: %+v", b)
	}
	cfg.SFWOnly = true
	if b := <-s.search(t.Context(), cfg, "AI"); b.Err != nil || len(b.Results) != 1 || b.Results[0].Title != "Studio" {
		t.Fatalf("wrong results with SFW: %+v", b)
	}
}

func TestSFWGenreMetadataCannotBreakBroadSearch(t *testing.T) {
	cfg := Settings{Providers: []Provider{{Name: "YTS"}}}
	s := searcher{client: &http.Client{Transport: fixture(func(r *http.Request) (int, string) {
		return 200, `{"data":{"movies":[
			{"title":"One","genres":["Drama","Adult"],"torrents":[{"hash":"1111111111111111111111111111111111111111"}]},
			{"title":"Two","genres":42,"torrents":[{"hash":"2222222222222222222222222222222222222222"}]}
		]}}`
	})}}
	if b := <-s.search(t.Context(), cfg, ""); b.Err != nil || len(b.Results) != 2 {
		t.Fatalf("lost a valid listing: %+v", b)
	}
	cfg.SFWOnly = true
	if b := <-s.search(t.Context(), cfg, ""); b.Err != nil || len(b.Results) != 1 || b.Results[0].Title != "Two" {
		t.Fatalf("misread genre labels: %+v", b)
	}
}

func TestSFWTitleMarkers(t *testing.T) {
	for _, title := range []string{"sample (18+)", "test_ＮＳＦＷ", "video.XxX.part2", "Adult-only edition", "[Hentai]", "Example Pornography"} {
		if !adultTitle(title) {
			t.Errorf("missed %q", title)
		}
	}
	for _, title := range []string{"Adult Swim", "Essex", "Modern art", "2018+ updates", "Class XXXII", "Middlesex", "18 miles"} {
		if adultTitle(title) {
			t.Errorf("unrelated title %q", title)
		}
	}
}
