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

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewclient"
)

// Config is what Run needs.
type Config struct {
	Client *reviewclient.Client
	// Terminal is read and written; stdin may hold the seed, and stdout belongs to the result.
	Terminal *os.File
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

// Run shows the review until the user quits or the review ends. It restores Terminal before it returns.
// Its error is ctx's when ctx ended first.
func Run(ctx context.Context, c Config) (Outcome, error) {
	reads, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newRoot(reads, c.Client)
	_, err := tea.NewProgram(m,
		tea.WithContext(ctx),
		tea.WithInput(c.Terminal),
		tea.WithOutput(c.Terminal),
		tea.WithEnvironment(c.Environ),
		tea.WithoutSignalHandler(),
	).Run()
	if ctx.Err() != nil {
		return Quit, ctx.Err()
	}
	if err != nil {
		return Quit, fmt.Errorf("run the terminal UI: %w", err)
	}
	if errors.Is(m.failure, reviewclient.ErrEnded) {
		return Ended, nil
	}
	return Quit, m.failure
}
