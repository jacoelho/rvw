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
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewclient"
)

// Config is what Run needs.
type Config struct {
	Client *reviewclient.Client
	// Copy puts a text on the clipboard.
	Copy func(ctx context.Context, text string) error
	// Browse shows the review in the browser. The TUI goes on.
	Browse   func(ctx context.Context) error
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
	m.copyText, m.browse = c.Copy, c.Browse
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

func runProgram(ctx context.Context, t Terminal, m tea.Model) error {
	_, err := tea.NewProgram(m,
		tea.WithContext(ctx),
		tea.WithInput(t.File),
		tea.WithOutput(t.File),
		tea.WithEnvironment(t.Environ),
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
