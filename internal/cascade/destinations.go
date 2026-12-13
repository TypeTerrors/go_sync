package cascade

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type routing struct {
	choices, draft map[string]dm.Choice
	correct        string
	optionSeq      int
	options        *peerOptions
	review         *review
}

type peerOptions struct {
	peer       dm.Peer
	job        string
	preference bool // Peers edits a default, never a job or the next-download draft.
	saving     bool
	loading    bool
	items      []dm.Destination
	row        int
	issue      string
}

type optionsResult struct {
	seq  int
	book dm.DestinationBook
	err  error
}

// Freeze explicit recipients and the source inputs while reviewing. "All"
// still admits future devices. Never freeze it to the discovery snapshot.
type review struct {
	requests []dm.Request
	rows     []reviewRoute
	scroll   int
	paste    string
}

type reviewRoute struct {
	peer   dm.Peer
	folder dm.Choice
}

func (m *model) editTargets() {
	m.editNextTargets()
	if j := m.job(); m.transfer && j.State == dm.NeedsDestination {
		m.correct = j.ID
		m.targetDraft = map[string]bool{}
		for _, id := range j.Targets {
			m.targetDraft[id] = true
		}
		m.draft = maps.Clone(j.Destinations)
	}
}

// Peers always configures the next download, even if the transfer behind
// the menu happens to be waiting for a destination correction.
func (m *model) editNextTargets() {
	m.selectPeers = true
	m.correct = ""
	m.targetDraft = maps.Clone(m.targets)
	m.draft = maps.Clone(m.choices)
	m.targetRow = 0
}

func (m model) routePeers() []dm.Peer {
	all := m.visiblePeers()
	stale := map[string]bool{}
	for id := range m.targetDraft {
		stale[id] = true
	}
	for id := range m.snap.Preferences {
		stale[id] = true
	}
	for id := range m.draft {
		stale[id] = true
	}
	for _, p := range all {
		delete(stale, p.ID)
	}
	for _, id := range slices.Sorted(maps.Keys(stale)) {
		all = append(all, dm.Peer{ID: id, Name: clean(id, 10)})
	}
	return all
}

func (m *model) targetKey(key string) tea.Cmd {
	list := m.routePeers()
	m.targetRow = min(m.targetRow, len(list))
	switch key {
	case "up", "down":
		m.targetRow = max(0, min(len(list), m.targetRow+step(key)))
	case " ":
		if m.targetRow == 0 {
			clear(m.targetDraft)
			return nil
		}
		id := list[m.targetRow-1].ID
		if m.targetDraft[id] {
			// Empty means every eligible device, including future arrivals.
			// Only an explicit choice on the All row can broaden the set.
			if len(m.targetDraft) > 1 {
				delete(m.targetDraft, id)
			}
		} else {
			m.targetDraft[id] = true
		}
	case "right":
		if m.targetRow > 0 {
			p := list[m.targetRow-1]
			if len(m.targetDraft) == 0 || m.targetDraft[p.ID] {
				return m.openOptions(p, "")
			}
		}
	case "enter", "esc", "u":
		defer func() { m.selectPeers = false; m.correct = ""; m.targetDraft = nil; m.draft = nil }()
		if key == "enter" {
			if m.correct != "" {
				req := dm.Request{Action: "reroute", ID: m.correct}
				applyRoutes(&req, m.targetDraft, m.draft)
				return m.submit([]dm.Request{req})
			}
			m.targets, m.choices = m.targetDraft, m.draft
			m.notice = "Receivers saved for the next download"
		}
	}
	return nil
}

func applyRoutes(req *dm.Request, targets map[string]bool, choices map[string]dm.Choice) {
	for id, selected := range targets {
		if selected {
			req.Peers = append(req.Peers, id)
		}
	}
	slices.Sort(req.Peers)
	for id, d := range choices {
		if len(req.Peers) == 0 || targets[id] {
			if req.Destinations == nil {
				req.Destinations = map[string]dm.Choice{}
			}
			req.Destinations[id] = d
		}
	}
}

func whyDefault(p dm.Peer) string {
	switch {
	case !p.Online:
		return "Offline · reconnect to request a location"
	case p.Role == peerprofile.Interactive:
		return "Send only · run gosync --service on that computer to receive"
	case p.Mode == "":
		return "Relayed peer · connect directly to request a location"
	case p.Mode == "off":
		return "Receiving is off on this device"
	case !p.Destinations:
		return "Older peer · update GoSync to request a location"
	}
	return ""
}

func (m *model) openOptions(p dm.Peer, job string) tea.Cmd {
	m.optionSeq++
	m.options = &peerOptions{peer: p, job: job, issue: whyDefault(p), items: []dm.Destination{{Label: "Default inbox", Available: true}}}
	if m.options.issue != "" {
		return nil
	}
	m.options.loading = true
	ctx, c, seq := m.ctx, m.client, m.optionSeq
	return func() tea.Msg {
		book, err := destinations(ctx, c, dm.DestinationRequest{Action: "list", Peer: p.ID})
		return optionsResult{seq, book, err}
	}
}

func (m *model) receivedOptions(msg optionsResult) {
	o := m.options
	if o == nil || msg.seq != m.optionSeq {
		return
	}
	o.loading = false
	if msg.err != nil {
		o.issue = msg.err.Error()
		return
	}
	if len(msg.book.Entries) == 0 {
		o.issue = "No named locations shared with this device"
	}
	o.items = append(o.items, msg.book.Entries...)
	selected := m.effectiveChoice(o.peer, m.draft, m.correct != "")
	if o.job != "" {
		selected = m.job().Destinations[o.peer.ID]
	}
	if selected.ID != "" {
		i := slices.IndexFunc(o.items, func(d dm.Destination) bool { return d.ID == selected.ID })
		if i >= 0 {
			o.row = i
		}
		if i < 0 || o.items[i].Revision != selected.Revision {
			o.issue = "Previous choice changed · select again"
		}
	}
}

func (m *model) optionKey(key string) tea.Cmd {
	o := m.options
	switch key {
	case "esc", "left":
		m.options = nil
	case "up", "down":
		o.row = max(0, min(len(o.items)-1, o.row+step(key)))
	case "enter", "s":
		if o.loading {
			return nil
		}
		d := o.items[o.row]
		if !d.Available {
			o.issue = "Location unavailable · ask the receiver to check it"
			return nil
		}
		if key == "s" || o.preference {
			return m.remember(o, d)
		}
		return m.choose(o, d)
	}
	return nil
}

func (m model) optionsView(body []string) {
	o := m.options
	w, n := m.width, len(body)
	body[0] = hot("  " + clean(o.peer.Name, 25) + "   /   Approved destinations")
	body[2] = dim("  The receiver controls these locations.")
	if o.job != "" {
		body[2] = dim("  Request a move after verification. The receiver has the final say.")
	}
	if o.preference {
		body[2] = dim("  Choose where this peer saves new downloads from this computer.")
		body[n-1] = dim("  Choose Default inbox to reset. Existing files stay put.")
	} else if saved, ok := m.snap.Preferences[o.peer.ID]; ok {
		body[n-1] = dim("  Remembered   " + clean(saved.Label, 30) + "   ·   s on Default inbox resets it")
	} else {
		body[n-1] = dim("  Press s to remember a location for future downloads on this device.")
	}
	if o.loading {
		body[5] = dim("  Reading approved locations…")
		if o.saving {
			body[5] = dim("  Saving your choice…")
		}
		return
	}
	start := max(0, o.row-(n-9))
	for i := start; i < min(len(o.items), start+n-8); i++ {
		item := o.items[i]
		info := item.Path
		if o.preference {
			info = ""
			if saved := m.snap.Preferences[o.peer.ID]; item.ID == saved.ID && item.Revision == saved.Revision {
				info = "Current"
			}
		}
		if !item.Available {
			info = item.Issue
		}
		mark := "○"
		if i == o.row {
			mark = "●"
		}
		row := "  " + mark + "  " + pad(clean(item.Label, 30), 33) + clean(info, w-40)
		body[4+i-start] = selectLine(row, i == o.row, w)
	}
	body[n-4] = rule(w)
	if o.issue != "" {
		body[n-3] = hot("  " + clean(o.issue, w-3))
	}
	if o.peer.Mode == "manual" {
		body[n-2] = dim("  The receiver must approve this copy.")
	}
}

func receiverRow(p dm.Peer, d dm.Choice, selected bool, w int) string {
	name := clean(p.Name, 21)
	mode := p.Mode
	if mode == "" {
		mode = "relayed"
	}
	if !p.Online {
		mode = "offline"
	}
	folder := cmp.Or(d.Label, "Default inbox")
	if d.ID != "" && d.Label == "" {
		folder = "Check choice"
	}
	if p.Mode == "manual" && d.ID == "" {
		folder = "Default inbox · ask"
	}
	mark := "[ ]"
	if selected {
		mark = "[✓]"
	}
	return "  " + mark + "  " + pad(name, 24) + pad(mode, 13) + pad(clean(folder, w-50), w-49) + "  ›"
}

func (m model) targetScreen(body []string) {
	w, n := m.width, len(body)
	body[0] = hot("  Receivers for this download")
	if m.correct != "" {
		body[0] = hot("  Correct destinations   /   " + clean(m.job().Name, w-34))
	}
	all := len(m.targetDraft) == 0
	list := m.routePeers()
	mark := "[ ]"
	if all {
		mark = "[✓]"
	}
	body[2] = selectLine("  "+mark+"  All eligible devices    ·    Include future peers", m.targetRow == 0, w)
	body[4] = dim("       " + pad("DEVICE", 24) + pad("RECEIVING", 13) + "DESTINATION")
	limit := n - 9
	start := max(0, m.targetRow-limit)
	for i := start; i < min(start+limit, len(list)); i++ {
		p := list[i]
		line := receiverRow(p, m.effectiveChoice(p, m.draft, m.correct != ""), all || m.targetDraft[p.ID], w)
		body[5+i-start] = selectLine(line, i+1 == m.targetRow, w)
	}
	if len(list) == 0 {
		body[6] = dim("  No peers yet. Local downloads still work.")
	}
	body[n-4] = rule(w)
	body[n-3] = dim("  Space selects receivers. → chooses a folder on an included device.")
	if m.targetRow > 0 && m.targetRow <= len(list) {
		p := list[m.targetRow-1]
		body[n-3] = dim("  " + clean(p.Name, 22) + "   ·   " + clean(p.ID, w-33))
		hint := whyDefault(p)
		switch {
		case !all && !m.targetDraft[p.ID]:
			hint = "Press Space to include this receiver before choosing its folder."
		case hint == "" && all:
			hint = "Space selects only this device. → keeps all receivers included."
		case hint == "" && len(m.targetDraft) == 1:
			hint = "Add another receiver first, or select All eligible devices above."
		}
		body[n-2] = dim("  " + cmp.Or(hint, "→ Choose a location without changing the receiver list"))
	}
}

// A review freezes one destination per included receiver. In automatic mode
// newly discovered services can still join, using their own default inbox.
func (m model) reviewRoutes(req *dm.Request, peers []dm.Peer) {
	req.ReviewedRoutes = true
	req.Peers = slices.Clone(req.Peers)
	req.Destinations = maps.Clone(req.Destinations)
	if req.Action == "reroute" {
		return
	}
	for _, p := range peers {
		if len(req.Peers) > 0 && !slices.Contains(req.Peers, p.ID) {
			continue
		}
		if _, ok := req.Destinations[p.ID]; ok {
			continue
		}
		d := m.snap.Preferences[p.ID]
		if d.ID == "" || len(req.Peers) == 0 && whyDefault(p) != "" {
			continue
		}
		if req.Destinations == nil {
			req.Destinations = make(map[string]dm.Choice)
		}
		req.Destinations[p.ID] = d
	}
}

func reviewRow(p dm.Peer, d dm.Choice, width int) (string, bool) {
	folder := cmp.Or(d.Label, "Default inbox")
	if d.ID != "" && d.Label == "" {
		folder = "Check choice"
	}
	state := ""
	switch {
	case !p.Online:
		state = " · offline"
	case p.Mode == "off" || p.Role == peerprofile.Interactive:
		state = " · unavailable"
	case d.ID != "" && (p.Mode == "" || !p.Destinations):
		state = " · unavailable"
	case p.Mode == "manual":
		state = " · approval"
	}
	// Include a short device ID to disambiguate identical names and labels.
	id := p.ID[:min(6, len(p.ID))]
	device := pad(clean(p.Name, 17), 18) + pad(id, 6)
	shown := clean(folder, max(12, width-33-ansi.StringWidth(state)))
	return device + " → " + shown + state, shown != folder
}

func (m *model) submit(reqs []dm.Request) tea.Cmd {
	if len(reqs) == 0 || m.busy {
		return nil
	}
	r := reqs[0]
	if len(reqs) == 1 && len(r.Peers) == 0 && len(r.Destinations) == 0 && r.Action != "reroute" {
		return m.send(reqs)
	}
	peers := m.routePeers()
	for _, id := range append(slices.Clone(r.Peers), slices.Sorted(maps.Keys(r.Destinations))...) {
		if !slices.ContainsFunc(peers, func(p dm.Peer) bool { return p.ID == id }) {
			peers = append(peers, dm.Peer{ID: id, Name: clean(id, 12)})
		}
	}
	reqs = slices.Clone(reqs)
	for i := range reqs {
		m.reviewRoutes(&reqs[i], peers)
	}
	r = reqs[0]
	var rows []reviewRoute
	for _, p := range peers {
		if len(r.Peers) != 0 && !slices.Contains(r.Peers, p.ID) {
			continue
		}
		rows = append(rows, reviewRoute{p, r.Destinations[p.ID]})
	}
	m.review = &review{requests: reqs, rows: rows}
	return nil
}

func (m *model) reviewKey(key string) tea.Cmd {
	v := m.review
	switch key {
	case "enter":
		if m.width < 72 || m.height < 20 {
			return nil
		}
		m.review = nil
		return m.send(v.requests)
	case "esc":
		m.review = nil
		if v.paste != "" {
			m.input.SetValue(v.paste)
			return m.input.Focus()
		}
	case "up", "down":
		v.scroll = max(0, min(len(v.rows)-1, v.scroll+step(key)))
	}
	return nil
}

func (m model) reviewScreen(body []string) {
	v := m.review
	w, n := m.width, len(body)
	r := v.requests[0]
	title := fmt.Sprintf("Review %d downloads", len(v.requests))
	if len(v.requests) == 1 {
		title = "Review download"
	}
	if r.Action == "reroute" {
		title = "Replace the blocked submission"
	}
	body[0] = hot("  " + title)
	names := []string{}
	for _, q := range v.requests {
		name := catalog.Kind(q.Source)
		if q.Action == "reroute" {
			name = m.job().Name
		}
		for _, item := range m.results {
			if item.Link == q.Source {
				name = item.Title
				break
			}
		}
		names = append(names, name)
		if len(names) >= 3 {
			break
		}
	}
	body[2] = strong(text, "  "+clean(strings.Join(names, "   ·   "), w-4))
	body[4] = dim("  On this device    ") + clean(cmp.Or(r.Folder, m.snap.Folder), w-22)
	scope := "All eligible devices, including future peers"
	if len(r.Peers) > 0 {
		scope = fmt.Sprintf("Selected devices only   ·   %d", len(r.Peers))
	}
	body[6] = hot("  " + scope)
	body[7] = dim("  RECEIVER                 → DESTINATION")
	body[n-3] = rule(w)
	body[n-2] = dim("  GoSync confirms each named location before fetching the file.")
	from := max(0, v.scroll-(n-12))
	for i := from; i < min(from+n-11, len(v.rows)); i++ {
		row := v.rows[i]
		line, shortened := reviewRow(row.peer, row.folder, w)
		body[8+i-from] = selectLine("  "+line, i == v.scroll, w)
		if i != v.scroll {
			continue
		}
		id := row.peer.ID
		ambiguous := slices.ContainsFunc(v.rows, func(other reviewRoute) bool {
			return other.peer.ID != id && strings.HasPrefix(other.peer.ID, id[:min(6, len(id))])
		})
		if ambiguous || shortened {
			body[n-3] = dim("  Receiver ID   ") + clean(id, w-18)
		}
		if shortened {
			// A 40-character wide-glyph label may take two lines at 72 columns.
			full := ansi.Hardwrap("  Destination   "+catalog.Clean(row.folder.Label), w-2, true)
			copy(body[n-2:], strings.Split(full, "\n"))
		}
	}
}
