// Package tui is rvw's terminal UI: a client of the review server that shows one running review.
//
// It owns the only Update, every request, the focus, the dialogs and the layout. The packages below it
// each draw one region from the data they are given.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewclient"
)

// Config is what Run needs.
type Config struct {
	Client *reviewclient.Client
	// Copy puts a text on the clipboard.
	Copy     func(ctx context.Context, text string) error
	Terminal Terminal
}

// Terminal is the terminal to draw on.
type Terminal struct {
	// File is read and written; stdin may hold the seed, and stdout belongs to the result.
	File *os.File
	// Environ describes the terminal, as os.Environ does: TERM, COLORTERM, NO_COLOR.
	Environ []string
}

// Outcome says why Run returned without an error.
type Outcome uint8

const (
	// Quit reports that the user left. The review goes on while another client shows it.
	Quit Outcome = iota
	// Ended reports that the review was sent, discarded or ended.
	Ended
)

// saveLimit is how long Run waits for the changes that the server has not confirmed when the user quits.
const saveLimit = 2 * time.Second

// ErrNotSaved reports that the user quit and changes may not have reached the review.
var ErrNotSaved = errors.New("the last changes may not be saved")

// Run shows the review until the user quits or the review ends. It restores Terminal before it returns.
// Its error is ctx's when ctx ended first, and ErrNotSaved when the user quit and the server did not confirm the
// changes in time.
func Run(ctx context.Context, c Config) (Outcome, error) {
	reads, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newRoot(reads, c.Client)
	m.copyText = c.Copy
	err := runProgram(ctx, c.Terminal, m)
	lost := m.writes.finish(saveLimit, cancel)
	switch {
	case err != nil:
		return Quit, errors.Join(err, lost)
	case errors.Is(m.failure, reviewclient.ErrEnded):
		return Ended, nil
	case m.failure != nil:
		return Quit, errors.Join(m.failure, lost)
	case lost != nil:
		return Quit, fmt.Errorf("%w: %w", ErrNotSaved, lost)
	}
	return Quit, nil
}

// imageEnvironment returns the environment that Bubble Tea chooses how to send pictures from. Rex shows the pictures of
// the Kitty protocol, but Bubble Tea does not know its name, so this gives it one that it knows. Bubble Tea still asks
// the terminal, because a program in a Rex pane that is a terminal itself passes the variables of Rex on.
func imageEnvironment(environ []string) []string {
	if tea.EnvMsg(environ).Getenv("TERM_PROGRAM") != "rex" {
		return environ
	}
	return append(slices.Clone(environ), "LC_TERMINAL=kitty")
}

// imageProtocol returns the protocol for pictures, or that Bubble Tea chooses it. herdr accepts Kitty pictures even when
// the terminal around it shows none, so there it is one that needs no pictures.
func imageProtocol(environ []string) tea.ImageProtocol {
	if tea.EnvMsg(environ).Getenv("HERDR_ENV") != "" {
		return tea.ImageProtocolHalfBlocks
	}
	return tea.ImageProtocolAuto
}

func runProgram(ctx context.Context, t Terminal, m tea.Model) error {
	_, err := tea.NewProgram(m,
		tea.WithContext(ctx),
		tea.WithInput(t.File),
		tea.WithOutput(t.File),
		tea.WithEnvironment(imageEnvironment(t.Environ)),
		tea.WithImageProtocol(imageProtocol(t.Environ)),
		tea.WithoutSignalHandler(),
	).Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("run the terminal UI: %w", err)
	}
	return nil
}
