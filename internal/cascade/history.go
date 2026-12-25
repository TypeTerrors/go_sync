package cascade

import (
	"slices"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
)

func terminal(j dm.Job) bool {
	return j.State == dm.Complete || j.State == dm.Canceled || j.State == dm.Removed || j.State == dm.Unavailable
}

func resumeLabel(j dm.Job) string {
	if j.ReviewZIP {
		return "Review ZIP"
	}
	return "Resume"
}

func (m *model) jobAction(k string, j dm.Job) tea.Cmd {
	if j.ID == "" {
		return nil
	}
	r := dm.Request{ID: j.ID}
	switch {
	case k == "r" && j.CanResend:
		r.Action = "resend"
	case k == "x" && terminal(j):
		r.Action = "forget"
	case k == "c" && !terminal(j):
		r.Action = "cancel"
	case k == "p" && j.State == dm.Paused || k == "r" && (j.State == dm.Failed || j.State == dm.Paused || j.State == dm.NeedsFolder || j.State == dm.NeedsDestination):
		r.Action = "resume"
	case k == "p" && dm.Active(j.State):
		r.Action = "pause"
	case k == "m" && j.State == dm.Offered:
		m.history = false
		r.Action = "accept"
		return m.pick([]dm.Request{r})
	case k == "m":
		return m.moveCopy(j)
	case k == "a" && j.State == dm.Offered:
		r.Action = "accept"
	default:
		return nil
	}
	r.Confirm = r.Action == "resume" && j.ReviewZIP
	if r.Confirm || r.Action == "cancel" || r.Action == "forget" {
		m.confirm = &r
		return nil
	}
	return m.send([]dm.Request{r})
}

func (m model) historyRow() int {
	return slices.IndexFunc(m.snap.Jobs, func(j dm.Job) bool { return j.ID == m.historyID })
}

func (m *model) historyKey(k string) tea.Cmd {
	if k == "j" || k == "esc" {
		m.history = false
		return nil
	}
	if k == "q" {
		return m.requestExit()
	}
	i := m.historyRow()
	if i < 0 {
		return nil
	}
	jobs := m.snap.Jobs
	switch k {
	case "home":
		i = 0
	case "end":
		i = len(jobs) - 1
	case "up", "down":
		i += step(k)
	case "pgup":
		i -= max(1, m.height-11)
	case "pgdown":
		i += max(1, m.height-11)
	case "enter":
		m.input.Blur()
		m.history, m.transfer, m.detail = false, true, false
		m.layout = transferView
		m.jobID, m.pendingID = m.historyID, ""
		m.deviceID = m.snap.Device.ID
		m.tree = treeFor(m.job())
		return nil
	default:
		return m.jobAction(k, jobs[i])
	}
	m.historyID = jobs[max(0, min(i, len(jobs)-1))].ID
	return nil
}

func (m model) historyScreen(l []string) {
	w := m.width
	jobs := m.snap.Jobs
	l[0] = ends(hot("Downloads"), dim(quantity(len(jobs), "job")), w)
	l[1] = rule(w)
	i := m.historyRow()
	if i < 0 {
		l[3] = dim("No downloads yet.")
		return
	}
	row := func(name, bytes, pct, status string) string {
		return pad(name, w-36) + right(bytes, 12) + right(pct, 8) + right(status, 16)
	}
	l[2] = dim(row("  NAME", "SIZE", "DONE", "LOCAL STATE"))
	limit := len(l) - 7
	start := max(0, i-limit+1)
	for n := start; n < min(len(jobs), start+limit); n++ {
		j := jobs[n]
		state := j.State
		if state == dm.NeedsDestination {
			state = "check target"
		}
		prefix := "  "
		if i == n {
			prefix = "› "
		}
		r := row(prefix+clean(j.Name, w-40), size(j.Total), percentage(progress(j.Device(m.snap.Device.ID), j.Total)), state)
		if n == i {
			r = label(highlight, accent, r)
		}
		l[3+n-start] = r
	}
	j := jobs[i]
	l[len(l)-3] = rule(w)
	l[len(l)-2] = ends(strong(text, clean(j.Name, w-20)), dim(j.Created.Local().Format("2006-01-02 15:04")), w)
	l[len(l)-1] = dim(clean(j.Path, w))
	if j.Error != "" {
		l[len(l)-1] = hot(clean(j.Error, w))
	}
}
