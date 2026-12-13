package sessions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// An invalid inbox must not stop a host's permanent job or existing transfers.
// The detailed filesystem error remains local; peer advertisements contain a
// short reason without the user's private absolute path.
type receiveIssue struct {
	public string
	cause  error
}

func (e receiveIssue) Error() string { return e.public + ": " + e.cause.Error() }
func (e receiveIssue) Unwrap() error { return e.cause }

func (m *Manager) receiveLabel() string {
	if m.cfg.SuspendReceivers || m.cfg.ReceiveMode != "automatic" || m.cfg.ReceiveFolder == "" {
		return ""
	}
	name := filepath.Base(m.cfg.ReceiveFolder)
	if name == "." || name == string(filepath.Separator) || !validLabel(name) {
		return "Incoming"
	}
	return name
}

func (m *Manager) receivingLocked() (ReceivingConfig, string) {
	if m.cfg.SuspendReceivers {
		return ReceivingConfig{Mode: "off"}, ""
	}
	cfg := ReceivingConfig{Mode: m.cfg.ReceiveMode, Folder: m.cfg.ReceiveFolder}
	if cfg.Mode != "automatic" {
		return cfg, ""
	}
	if _, err := m.receivingRootLocked(); err != nil {
		cfg.Error = err.Error()
		var issue receiveIssue
		if errors.As(err, &issue) {
			return cfg, issue.public
		}
		return cfg, "Incoming folder is unavailable"
	}
	cfg.Error = m.receiveError
	// A past disk/engine error is not a permanent admission veto. A later
	// offer must be allowed to retry after the external problem is repaired.
	return cfg, ""
}

// Resolve before creating anything. The inbox itself is not a synchronized
// root: each accepted session owns one exclusive child. Existing source jobs
// take precedence when an upgrade introduces an overlapping default inbox.
func (m *Manager) receivingRootLocked() (string, error) {
	root, err := canonicalSelection(m.cfg.ReceiveFolder)
	if err != nil {
		return "", receiveIssue{"Incoming folder is unavailable", err}
	}
	if m.receiveRoot != "" && root != m.receiveRoot {
		return "", receiveIssue{"Incoming folder identity changed", fmt.Errorf("restore the configured folder before receiving")}
	}
	for _, reserved := range append([]string{m.cfg.StateDir}, m.cfg.ReservedRoots...) {
		if overlaps(root, reserved) {
			return "", receiveIssue{"Incoming folder overlaps synchronization or private state", fmt.Errorf("choose a separate incoming folder")}
		}
	}
	for _, r := range m.jobs {
		s := r.saved.Session
		if s.Folder == "" || terminal(s.State) {
			continue
		}
		if s.Role == "send" && within(root, s.Folder) {
			return "", receiveIssue{"Incoming folder overlaps a source transfer", fmt.Errorf("session %s owns the source folder", s.ID)}
		}
		// Children owned by other receivers are expected; a receiver owning the
		// inbox itself or an ancestor would also observe every new session.
		if s.Role == "receive" && within(root, s.Folder) {
			return "", receiveIssue{"Incoming folder is already owned by another transfer", fmt.Errorf("session %s owns the receiving root", s.ID)}
		}
	}
	m.receiveRoot = root
	return root, nil
}

func (m *Manager) checkSourceInboxLocked(root string) error {
	if m.cfg.ReceiveMode == "automatic" {
		if inbox, err := m.receivingRootLocked(); err == nil && within(inbox, root) {
			return fmt.Errorf("source overlaps the automatic incoming folder; choose a separate source folder")
		}
	}
	return nil
}

func within(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func (m *Manager) availableReceiveSlotLocked() bool {
	count := 0
	for _, r := range m.jobs {
		if r.running {
			count++
		}
	}
	return count < maxActive
}

func incomingName(label string) string {
	var b strings.Builder
	for _, r := range label {
		if b.Len()+utf8.RuneLen(r) > 80 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-' || r == '_' || r == ' ' {
			b.WriteRune(r)
		}
	}
	name := strings.Trim(b.String(), " -_")
	if name == "" {
		return "Transfer"
	}
	return name
}

func (m *Manager) automaticReceive(ctx context.Context, r *record, label string) error {
	m.mu.Lock()
	unneeded := m.cfg.ReceiveMode != "automatic" || r.saved.Session.Role != "receive" || terminal(r.saved.Session.State) || r.running
	m.mu.Unlock()
	if unneeded {
		return nil
	}
	// Serialize with a local Cancel/Resume/Accept. In particular, an offer
	// arriving as a worker stops must never undo a local cancellation.
	r.command.Lock()
	defer r.command.Unlock()
	r.op.Lock()
	defer r.op.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx.Err() != nil || ctx.Err() != nil {
		return status.Error(codes.Unavailable, "GoSync is stopping or the offer was canceled")
	}
	s := &r.saved.Session
	if m.cfg.ReceiveMode != "automatic" || s.Role != "receive" || terminal(s.State) || r.running {
		return nil
	}
	if s.Folder == "" && s.State != "offered" || s.Folder != "" && !r.saved.Automatic {
		return nil
	}
	if !m.availableReceiveSlotLocked() {
		return status.Error(codes.ResourceExhausted, "receiver is busy; the transfer will retry automatically")
	}
	fail := func(public string, err error) error {
		m.receiveError = public + ": " + err.Error()
		return status.Error(codes.FailedPrecondition, public+"; the transfer will retry automatically")
	}
	if s.Folder == "" {
		root, err := m.receivingRootLocked()
		if err != nil {
			public := "Incoming folder is unavailable"
			var issue receiveIssue
			if errors.As(err, &issue) {
				public = issue.public
			}
			return fail(public, err)
		}
		if err = os.MkdirAll(root, 0700); err != nil {
			return fail("Cannot create the incoming folder", err)
		}
		if resolved, resolveErr := canonicalDirectory(root, false); resolveErr != nil || resolved != root {
			return fail("Incoming folder identity changed", fmt.Errorf("refusing to follow a replaced incoming folder"))
		}
		directory, err := os.OpenRoot(root)
		if err != nil {
			return fail("Cannot open the incoming folder", err)
		}
		defer directory.Close()
		// Journal the exclusive random destination before creating it. A crash
		// between reservation and mkdir resumes the same path on the next offer.
		for {
			suffix, err := randomHex(12)
			if err != nil {
				return fail("Cannot allocate an incoming destination", err)
			}
			name := incomingName(label) + "-" + suffix
			if _, err = directory.Lstat(name); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				return fail("Cannot inspect the incoming destination", err)
			}
			candidate := filepath.Join(root, name)
			if err = m.checkRootLocked(candidate, s.ID); err != nil {
				return fail("Incoming destination overlaps another GoSync folder", err)
			}
			s.Folder = candidate
			r.saved.Automatic, r.saved.ReceiveRoot = true, root
			break
		}
	}
	// Allocation errors keep a pending offer; start errors keep its already
	// reserved destination. Both are retried by the sender without another UI.
	s.State, s.Error, s.Updated = "watching", "", time.Now()
	if err := m.persistLocked(r); err != nil {
		return fail("Cannot save the incoming transfer", err)
	}
	if err := m.startLocked(r); err != nil {
		s.State, s.Error = "attention", err.Error()
		_ = m.persistLocked(r)
		return fail("Cannot start the incoming transfer", err)
	}
	m.receiveError = ""
	return nil
}

func (m *Manager) prepareAutomaticDestinationLocked(r *record) error {
	s := r.saved.Session
	if !r.saved.Automatic || r.saved.ReceiveRoot == "" || filepath.Dir(s.Folder) != r.saved.ReceiveRoot {
		return fmt.Errorf("invalid automatic destination reservation")
	}
	root, err := canonicalDirectory(r.saved.ReceiveRoot, false)
	if err != nil || root != r.saved.ReceiveRoot {
		return fmt.Errorf("reserved incoming root is missing or changed")
	}
	if err = m.checkRootLocked(s.Folder, s.ID); err != nil {
		return err
	}
	directory, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer directory.Close()
	name := filepath.Base(s.Folder)
	if err = directory.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := directory.Lstat(name)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("reserved incoming destination is not a directory")
	}
	resolved, err := canonicalDirectory(s.Folder, false)
	if err != nil || resolved != s.Folder {
		return fmt.Errorf("reserved incoming destination identity changed")
	}
	if r.saved.Origin == "" {
		entries, err := os.ReadDir(s.Folder)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return fmt.Errorf("reserved incoming destination contains unrelated files; they were left untouched")
		}
	}
	return nil
}
