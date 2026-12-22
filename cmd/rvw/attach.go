//go:build darwin

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/tui"
)

// attach shows a running review of the current worktree in this terminal: the one with the ID, or any for an empty id.
func attach(ctx context.Context, msg *slog.Logger, id string) int {
	running, err := findRunning(ctx, msg, id)
	if err == nil {
		err = show(ctx, msg, running)
	}
	if err != nil {
		return failed(ctx, msg, "cannot show a review in this terminal", err)
	}
	return exitOK
}

// findRunning returns at least one review.
func findRunning(ctx context.Context, msg *slog.Logger, id string) ([]review.Running, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	repo, err := source.Open(ctx, wd)
	if err != nil {
		return nil, err
	}
	defer closeRepo(msg, repo)
	dir, err := review.DraftDir()
	if err != nil {
		return nil, err
	}
	running, err := review.RunningReviews(dir, repo.TopLevel())
	if err != nil {
		msg.Warn("some running reviews may be missing", "err", err)
	}
	if len(running) == 0 {
		return nil, errors.New("no review runs in this worktree")
	}
	if id != "" {
		running = slices.DeleteFunc(running, func(r review.Running) bool { return r.ID != id })
		if len(running) == 0 {
			return nil, fmt.Errorf("no review with the ID %q runs in this worktree", id)
		}
	}
	return running, nil
}

// show runs the terminal UI on the controlling terminal, so that it works with stdin and stdout redirected.
func show(ctx context.Context, msg *slog.Logger, running []review.Running) (err error) {
	file, err := openTTY()
	if err != nil {
		return fmt.Errorf("open the terminal: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	choice := 0
	if len(running) > 1 {
		choices := make([]tui.Choice, len(running))
		for i, r := range running {
			choices[i] = tui.Choice{Source: r.Source, Started: r.Started}
		}
		var chosen bool
		if choice, chosen, err = tui.Choose(ctx, terminalOf(file), choices); err != nil || !chosen {
			return err
		}
	}
	if running[choice].Build != buildVersion() {
		return errors.New("this review was started by another version of rvw; finish it in the browser, or start it again with this version")
	}
	_, err = runTUI(ctx, msg, file, running[choice].URL)
	return err
}

func terminalOf(file *os.File) tui.Terminal { return tui.Terminal{File: file, Environ: os.Environ()} }

// runTUI shows the review at url on file until the terminal UI closes. It warns when the human quit and changes may
// not be saved.
func runTUI(ctx context.Context, msg *slog.Logger, file *os.File, url string) (tui.Outcome, error) {
	client, err := reviewclient.New(url)
	if err != nil {
		return tui.Quit, err
	}
	browse := func(ctx context.Context) error {
		openErr := openURL(ctx, url)
		if openErr != nil {
			// The URL holds the session token, which must not reach the screen.
			return errors.New(strings.ReplaceAll(openErr.Error(), url, "the review"))
		}
		return nil
	}
	outcome, err := tui.Run(ctx, tui.Config{Client: client, Copy: copyText, Browse: browse, Terminal: terminalOf(file)})
	if errors.Is(err, tui.ErrNotSaved) {
		msg.Warn("the terminal UI was closed", "err", err)
		return outcome, nil
	}
	return outcome, err
}

// copyText puts text on the clipboard.
func copyText(ctx context.Context, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pbcopy")
	// Without a UTF-8 locale pbcopy reads its input as Mac Roman.
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	cmd.Stdin = strings.NewReader(text)
	if out, err := cmd.CombinedOutput(); err != nil {
		return errWithOutput(fmt.Errorf("pbcopy: %w", err), out)
	}
	return nil
}

// buildVersion names the commit rvw was built from, or its release tag.
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}
