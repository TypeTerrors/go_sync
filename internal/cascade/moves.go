package cascade

import (
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
)

func canMove(state string, local bool) bool {
	switch state {
	case dm.Offered, dm.Running, dm.Paused, dm.Failed, dm.NeedsFolder, dm.Queued, dm.Waiting:
		return true
	case dm.Complete:
		return local
	}
	return false
}

// The history list always acts on the local device. In the peer tree, the
// action follows the highlighted row and never silently falls back to local.
func (m *model) moveCopy(j dm.Job) tea.Cmd {
	if !m.history && m.deviceID != "" && m.deviceID != m.snap.Device.ID {
		p := j.Device(m.deviceID)
		if j.Origin != m.snap.Device.ID {
			m.notice = "Only the source can request a move on another device"
			return nil
		}
		if !canMove(p.State, false) {
			m.notice = "Finished copies can only be moved on their own device"
			return nil
		}
		for _, peer := range m.snap.Peers {
			if peer.ID == p.ID {
				if issue := whyDefault(peer); issue != "" {
					m.notice = issue
					return nil
				}
				return m.openOptions(peer, j.ID)
			}
		}
		m.notice = "Connect directly to the receiver to request a move"
		return nil
	}
	if !canMove(j.State, true) {
		m.notice = "This copy cannot be moved right now"
		return nil
	}
	m.history = false
	m.jobID, m.deviceID = j.ID, m.snap.Device.ID
	return m.pick([]dm.Request{{Action: "move", ID: j.ID, Confirm: j.State == dm.Complete || j.MovingPublished}})
}

type preferenceResult struct {
	optionsResult
	peer string
}

func (m *model) remember(o *peerOptions, d dm.Destination) tea.Cmd {
	req := dm.DestinationRequest{Peer: o.peer.ID, Action: "remember", ID: d.ID, Revision: d.Revision}
	if d.ID == "" {
		req.Action = "reset"
	}
	o.loading, o.saving = true, true
	ctx, c, seq := m.ctx, m.client, m.optionSeq
	return func() tea.Msg {
		book, err := destinations(ctx, c, req)
		return preferenceResult{optionsResult{seq, book, err}, req.Peer}
	}
}

func (m *model) savedPreference(msg preferenceResult) {
	if msg.seq != m.optionSeq {
		return
	}
	if msg.err == nil {
		m.snap.Preferences = msg.book.Preferences
	}
	o := m.options
	if o == nil || msg.peer != o.peer.ID {
		return
	}
	o.loading, o.saving = false, false
	if msg.err != nil {
		o.issue = msg.err.Error()
		return
	}
	if o.preference {
		m.savedPeer, m.options = msg.peer, nil
		return
	}
	if _, set := msg.book.Preferences[msg.peer]; set {
		o.issue = "Saved for future downloads · Enter to use now"
	} else {
		o.issue = "Saved choice cleared · Enter to use the inbox now"
	}
}

func (m model) preferred(p dm.Peer) dm.Choice {
	if whyDefault(p) != "" {
		return dm.Choice{}
	}
	return m.snap.Preferences[p.ID]
}

func (m model) effectiveChoice(p dm.Peer, choices map[string]dm.Choice, correcting bool) dm.Choice {
	if d, ok := choices[p.ID]; ok || correcting {
		return d
	}
	if m.targetDraft[p.ID] {
		return m.snap.Preferences[p.ID]
	}
	return m.preferred(p)
}

func (m *model) choose(o *peerOptions, d dm.Destination) tea.Cmd {
	m.options = nil
	choice := dm.Choice{ID: d.ID, Label: d.Label, Revision: d.Revision}
	if o.job != "" {
		return m.send([]dm.Request{{Action: "move", ID: o.job, Destinations: map[string]dm.Choice{o.peer.ID: choice}}})
	}
	if m.draft == nil {
		m.draft = map[string]dm.Choice{}
	}
	// An explicit selection stays attached even if the peer goes offline
	// or a saved preference changes before review.
	if m.correct != "" && d.ID == "" {
		delete(m.draft, o.peer.ID)
	} else {
		m.draft[o.peer.ID] = choice
	}
	return nil
}
