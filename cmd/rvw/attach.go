//go:build darwin

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/tui"
)

// attach shows the running review of the current worktree in this terminal.
func attach(ctx context.Context, msg *slog.Logger) int {
	running, err := findRunning(ctx, msg)
	if err != nil {
		return failed(ctx, msg, "cannot attach to a review", err)
	}
	if err := show(ctx, running); err != nil {
		return failed(ctx, msg, "the review in the terminal stopped", err)
	}
	return exitOK
}

func findRunning(ctx context.Context, msg *slog.Logger) (review.Running, error) {
	wd, err := os.Getwd()
	if err != nil {
		return review.Running{}, err
	}
	repo, err := source.Open(ctx, wd)
	if err != nil {
		return review.Running{}, err
	}
	defer closeRepo(msg, repo)
	dir, err := review.DraftDir()
	if err != nil {
		return review.Running{}, err
	}
	running, err := review.RunningReviews(dir, repo.TopLevel())
	if err != nil {
		return review.Running{}, err
	}
	if len(running) == 0 {
		return review.Running{}, errors.New("no review runs in this worktree")
	}
	return running[0], nil
}

// show runs the terminal UI on the controlling terminal, so that it works with stdin and stdout redirected.
func show(ctx context.Context, running review.Running) (err error) {
	client, err := reviewclient.New(running.URL)
	if err != nil {
		return err
	}
	terminal, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open the terminal: %w", err)
	}
	defer func() { err = errors.Join(err, terminal.Close()) }()
	_, err = tui.Run(ctx, tui.Config{Client: client, Terminal: terminal, Environ: os.Environ()})
	return err
}
