package catalog

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// SFW is a local, best-effort filter on listing metadata. Never fetch the
// payload or inspect tracker URLs to decide whether to show a search result.
var adultMarker = regexp.MustCompile(`(?i)(^|[^\pL\pN])(` +
	`nsfw|xxx|porn(o|ography|ographic)?|hentai|erotica|onlyfans|r18|18\s*\+|x[ ._-]?rated|` +
	`adult[ ._-]+(only|content|video|entertainment))($|[^\pL\pN])`)

func adultTitle(value string) bool {
	return adultMarker.MatchString(norm.NFKC.String(value))
}

func adultLabel(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "adult", "adults", "explicit", "x-rated", "mature 18+":
		return true
	}
	return adultTitle(value)
}

// Providers may send a single label, a list or no category at all. Ignore
// unfamiliar shapes instead of rejecting every result from that service.
func adultLabels(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	if raw[0] == '[' {
		var labels []string
		_ = json.Unmarshal(raw, &labels)
		return slices.ContainsFunc(labels, adultLabel)
	}
	var label string
	return json.Unmarshal(raw, &label) == nil && adultLabel(label)
}

func flagged(value string) bool {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(value), `"`)) {
	case "true", "1", "yes", "explicit":
		return true
	}
	return false
}

// RSS and Atom feeds can carry text labels, explicit flags or numeric
// Torznab categories. The 6000 range belongs to adult listings.
func adultField(name, value string) bool {
	switch strings.ToLower(name) {
	case "category":
		if code := count(value); code >= 6000 && code < 7000 {
			return true
		}
		return adultLabel(value)
	case "genre", "rating":
		return adultLabel(value)
	case "adult", "is_adult", "explicit", "nsfw", "is_nsfw":
		return flagged(value)
	}
	return false
}

// Any source can identify an adult listing. Retain only the content IDs needed
// to remove earlier aliases and keep later ones out of this search.
func (b *Batch) filterSFW(hidden map[string]bool) {
	b.Results = slices.DeleteFunc(b.Results, func(r Result) bool {
		id := r.ID()
		if r.adult && !hidden[id] {
			hidden[id] = true
			if b.hidden == nil {
				b.hidden = make(map[string]bool)
			}
			b.hidden[id] = true
		}
		return hidden[id]
	})
}

// AppendTo adds this batch and removes any newly identified adult matches
// from earlier batches. The caller can then merge and sort the visible rows.
func (b Batch) AppendTo(rows []Result) []Result {
	if len(b.hidden) != 0 {
		rows = slices.DeleteFunc(rows, func(r Result) bool { return b.hidden[r.ID()] })
	}
	return append(rows, b.Results...)
}
