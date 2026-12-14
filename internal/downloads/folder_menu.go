package downloads

import (
	"path"
	"strings"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	pb "github.com/TypeTerrors/go_sync/proto"
)

// Both supported receivers use slash-separated names. Never normalize a
// caller's input into a different path. The same checks protect the TUI
// from malformed replies, terminal control sequences and ambiguous names.
const maxFolderPage = 40

func validFolderPath(folder string) bool {
	if !strings.HasPrefix(folder, "/") || len(folder) > 4096 {
		return false
	}
	for part := range strings.SplitSeq(folder[1:], "/") {
		if !dm.ValidFolderName(part) {
			return false
		}
	}
	return true
}

func validFolderQuery(folder, after string) bool {
	return folder == "" && after == "" || validFolderPath(folder) && (after == "" || dm.ValidFolderName(after))
}

func readFolderPage(q *dm.FolderQuery, p *pb.PeerFolderPage) *dm.FolderPage {
	if p == nil || len(p.ProtoReflect().GetUnknown()) != 0 || p.Path != q.Path || !validFolderQuery(q.Path, q.After) ||
		len(p.Entries) > maxFolderPage || p.FreeBytes < -1 ||
		p.SelectToken != "" && !validID(p.SelectToken) || p.CreateToken != "" && !validID(p.CreateToken) ||
		p.Parent != "" && (!validFolderPath(p.Parent) || p.Parent != path.Dir(p.Path)) ||
		p.Next != "" && (len(p.Entries) != maxFolderPage || p.Next != p.Entries[maxFolderPage-1]) {
		return nil
	}
	if p.Path == "" {
		if p.SelectToken != "" || p.CreateToken != "" || p.Next != "" || p.FreeBytes != -1 {
			return nil
		}
		seen := make(map[string]bool)
		for _, place := range p.Entries {
			if !validFolderPath(place) || seen[place] {
				return nil
			}
			seen[place] = true
		}
	} else {
		previous := q.After
		for _, name := range p.Entries {
			if name <= previous || !dm.ValidFolderName(name) || len(p.Path)+1+len(name) > 4096 {
				return nil
			}
			previous = name
		}
	}
	return &dm.FolderPage{
		Path: p.Path, Parent: p.Parent, Entries: p.Entries, Next: p.Next, FreeBytes: p.FreeBytes,
		SelectToken: p.SelectToken, CreateToken: p.CreateToken,
	}
}
