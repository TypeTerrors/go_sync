package cascade

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type receivingClient struct {
	testClient
	book dm.DestinationBook
	err  error
}

func (c *receivingClient) Destinations(_ context.Context, req dm.DestinationRequest) (dm.DestinationBook, error) {
	if c.err != nil {
		return dm.DestinationBook{}, c.err
	}
	switch req.Action {
	case "list":
	case "mode":
		c.book.Device.Mode = req.Mode
	default:
		return dm.DestinationBook{}, errors.New("unexpected edit")
	}
	return c.book, nil
}

func (c *receivingClient) Activity(context.Context) (control.Activity, error) {
	return control.Activity{PID: 42, Downloads: dm.Activity{Device: c.book.Device}}, nil
}

func receivingModel(t *testing.T) (model, *receivingClient) {
	t.Helper()
	m := reference(t)
	m.width, m.height = 72, 20
	c := &receivingClient{book: dm.DestinationBook{
		Device:  dm.Peer{Name: "Studio", Mode: "manual"},
		Default: dm.Destination{Label: "Default inbox", Available: true},
	}}
	m.client = c
	return m, c
}

func receivingStep(m *model, msg tea.Msg) tea.Cmd {
	next, cmd := m.Update(msg)
	*m = next.(model)
	return cmd
}

func TestReceivingPolicyFromSettings(t *testing.T) {
	m, c := receivingModel(t)
	receivingStep(&m, m.openReceiving(true)())
	if m.receiving.form != "mode" || m.receiving.selection != 1 {
		t.Fatal("policy did not open on the host's current choice")
	}
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyDown})
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.page != pageSettings || c.book.Device.Mode != "manual" {
		t.Fatal("cancel did not return directly to settings without changes")
	}

	receivingStep(&m, m.openReceiving(true)())
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyDown})
	c.err = errors.New("save failed")
	save := receivingStep(&m, tea.KeyMsg{Type: tea.KeyEnter})
	receivingStep(&m, save())
	if m.page != pageReceiving || !strings.Contains(ansi.Strip(m.View()), "save failed") || c.book.Device.Mode != "manual" {
		t.Fatal("failed save dismissed the policy or changed the host")
	}
	c.err = nil
	save = receivingStep(&m, tea.KeyMsg{Type: tea.KeyEnter})
	refresh := receivingStep(&m, save())
	if refresh == nil || m.page != pageSettings || m.snap.Device.Mode != "off" {
		t.Fatal("saved policy missing from settings")
	}
	receivingStep(&m, refresh())
	if m.host.Downloads.Device.Mode != "off" {
		t.Fatal("host was not refreshed after applying the policy")
	}
}

func TestReceivingPolicyFromDestinations(t *testing.T) {
	m, _ := receivingModel(t)
	receivingStep(&m, m.openReceiving(false)())
	key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}}
	receivingStep(&m, key)
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.page != pageReceiving || !strings.Contains(ansi.Strip(m.View()), "Default inbox") {
		t.Fatal("cancel from destinations did not return to the inbox")
	}
	receivingStep(&m, key)
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyUp})
	save := receivingStep(&m, tea.KeyMsg{Type: tea.KeyEnter})
	receivingStep(&m, save())
	if m.page != pageReceiving || m.snap.Device.Mode != "automatic" || !strings.Contains(ansi.Strip(m.View()), "updated policy") {
		t.Fatal("saving from destinations did not keep the list in view")
	}
}

func TestReceivingSaveDoesNotInterruptNavigation(t *testing.T) {
	m, _ := receivingModel(t)
	receivingStep(&m, m.openReceiving(true)())
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyDown})
	save := receivingStep(&m, tea.KeyMsg{Type: tea.KeyEnter})
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyF2})
	receivingStep(&m, save())
	if m.page != pageMenu || m.snap.Device.Mode != "off" {
		t.Fatal("a late save should update receiving without leaving the menu")
	}
}

func TestReceivingListErrorRetryAndLateResult(t *testing.T) {
	m, c := receivingModel(t)
	checkUnavailable := func(want string) {
		t.Helper()
		view := ansi.Strip(m.View())
		if !strings.Contains(view, want) || strings.Contains(view, "Automatic") || strings.Contains(view, "Enter") || strings.Contains(view, "Add") {
			t.Fatal(view)
		}
		if cmd := receivingStep(&m, tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || m.receiving.picker != nil {
			t.Fatal("allowed an edit without settings")
		}
	}
	late := m.openReceiving(false)()
	checkUnavailable("Reading peer settings")
	receivingStep(&m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.page != pageSettings {
		t.Fatal("cannot leave during a read")
	}
	c.err = errors.New("disconnected")
	read := m.openReceiving(true)
	receivingStep(&m, late)
	checkUnavailable("Reading peer settings")
	receivingStep(&m, read())
	checkUnavailable("disconnected")
	c.err = nil
	retry := receivingStep(&m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	receivingStep(&m, retry())
	if m.receiving.form != "mode" || m.receiving.selection != 1 {
		t.Fatal("retry lost the selected settings action")
	}
}

func TestPrivateReceivingDoesNotOfferPolicies(t *testing.T) {
	m, c := receivingModel(t)
	c.book.Private, c.book.Device.Mode = true, "automatic"
	for _, direct := range []bool{true, false} {
		receivingStep(&m, m.openReceiving(direct)())
		receivingStep(&m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "Receiving is off") || strings.Contains(view, "Automatic") || strings.Contains(view, "m Change") || m.receiving.form == "mode" {
			t.Fatal(view)
		}
		if strings.Contains(view, "Default inbox") == direct {
			t.Fatal("private hosts should retain the local inbox editor under destinations")
		}
		receivingStep(&m, tea.KeyMsg{Type: tea.KeyEsc})
		if m.page != pageSettings {
			t.Fatal("private screen did not return to settings")
		}
	}
}
