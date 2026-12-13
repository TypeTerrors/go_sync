// Package tui is a terminal client of the daemon's local session controller.
// Closing this UI never cancels a transfer or stops an engine.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"

	sessions "github.com/TypeTerrors/go_sync/internal/sessionmodel"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
)

type Client interface {
	Snapshot(context.Context) (sessions.Snapshot, error)
	Create(context.Context, sessions.CreateRequest) (sessions.Session, error)
	Accept(context.Context, string, string) (sessions.Session, error)
	Finish(context.Context, string) error
	Cancel(context.Context, string) error
	Resume(context.Context, string) error
	AddPeer(context.Context, string) (sessions.Peer, error)
}

type Options struct {
	StartAtNew bool
	SessionID  string
}

// New builds the folder client for the shared terminal workspace.
func New(ctx context.Context, client Client, options Options) tea.Model {
	return newModel(ctx, client, options)
}

func CheckTerminal() error {
	if !isatty.IsTerminal(os.Stdin.Fd()) && !isatty.IsCygwinTerminal(os.Stdin.Fd()) {
		return fmt.Errorf("the transfer menu requires an interactive terminal; use gosync session --help for scripting commands")
	}
	return nil
}

// Run attaches to an existing local daemon. It deliberately has no service
// installation or engine-start fallback.
func Run(ctx context.Context, client Client, options Options) error {
	if err := CheckTerminal(); err != nil {
		return err
	}
	uiCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The CLI owns SIGINT/SIGTERM through its context. Installing Bubble Tea's
	// additional handler races context cancellation: its signal goroutine can
	// block sending QuitMsg after the event loop exits, deadlocking shutdown.
	_, err := tea.NewProgram(newModel(uiCtx, client, options), tea.WithContext(uiCtx),
		tea.WithoutSignalHandler(), tea.WithAltScreen()).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
