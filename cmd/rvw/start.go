//go:build darwin

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/jacoelho/rvw/internal/pane"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/tui"
)

// notesKept bounds the messages kept while the terminal UI is on the screen.
const notesKept = 1 << 20

// restoreLimit is how long an exit at the second signal waits for the terminal UI to give the terminal back.
const restoreLimit = 3 * time.Second

// uiClosed is the message when the human closed the terminal UI.
const uiClosed = "the terminal UI was closed"

// paneLimit is how long the terminal UI may take to connect from a new pane before the browser opens.
const paneLimit = 10 * time.Second

// held passes writes on to w. While it holds, it keeps them until release instead.
type held struct {
	w       io.Writer
	kept    []byte
	limit   int // of kept; 0 is no limit
	dropped int // writes that did not fit
	mu      sync.Mutex
	holding bool
}

func (h *held) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.holding {
		return h.w.Write(p)
	}
	if h.limit > 0 && len(h.kept)+len(p) > h.limit {
		h.dropped++
	} else {
		h.kept = append(h.kept, p...)
	}
	return len(p), nil
}

func (h *held) hold() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.holding = true
}

// release writes what was kept.
func (h *held) release() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	kept := h.kept
	if h.dropped > 0 {
		kept = fmt.Appendf(kept, "%d more messages were dropped\n", h.dropped)
	}
	h.kept, h.dropped, h.holding = nil, 0, false
	if len(kept) == 0 {
		return nil
	}
	_, err := h.w.Write(kept)
	return err
}

// startTerminal is the terminal where a person started rvw. The terminal UI owns it while it runs, so rvw's
// messages, and the result when it goes to a terminal, wait until the UI has closed.
type startTerminal struct {
	file     *os.File
	notes    *held
	result   *held
	printed  func() error  // called when no result waits any more; set it before show
	closed   chan struct{} // closed when the UI no longer uses the terminal
	printErr error         // of result; read it after closed
}

// findStartTerminal reports false when nobody can use a terminal UI where rvw was started: rvw has no controlling
// terminal, runs in its background, or the terminal cannot draw.
func findStartTerminal(notes *held, stdout io.Writer) (*startTerminal, bool) {
	if term := os.Getenv("TERM"); term == "" || term == "dumb" {
		return nil, false
	}
	file, err := openTTY()
	if err != nil {
		return nil, false
	}
	group, err := unix.IoctlGetInt(int(file.Fd()), unix.TIOCGPGRP)
	if err != nil || group != syscall.Getpgrp() {
		_ = file.Close() //nolint:errcheck // nothing was written to it
		return nil, false
	}
	t := &startTerminal{file: file, notes: notes, result: &held{w: stdout}, closed: make(chan struct{})}
	return t, true
}

func openTTY() (*os.File, error) { return os.OpenFile("/dev/tty", os.O_RDWR, 0) }

func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	_, err := unix.IoctlGetTermios(int(file.Fd()), unix.TIOCGETA)
	return err == nil
}

// show runs the terminal UI until it closes.
func (t *startTerminal) show(ctx context.Context, url string) (tui.Outcome, error) {
	defer close(t.closed)
	t.notes.hold()
	t.result.hold()
	outcome, err := runTUI(ctx, t.file, url)
	err = errors.Join(err, t.file.Close(), t.notes.release())
	if t.printErr = t.result.release(); t.printErr == nil {
		err = errors.Join(err, t.printed())
	}
	return outcome, err
}

// waitClosed waits a limited time for the UI to give the terminal back. Its error says why a result that waited for
// that is not printed.
func (t *startTerminal) waitClosed() error {
	select {
	case <-t.closed:
		return t.printErr
	case <-time.After(restoreLimit):
		return errors.New("the terminal UI did not close")
	}
}

// opener shows a running review to the human.
type opener struct {
	msg      *slog.Logger
	terminal *startTerminal  // nil unless a person started rvw in one
	attached <-chan struct{} // closed when a terminal UI is connected
	running  review.Running
	web      bool // only the browser
}

// open shows the review in the terminal where rvw was started, else in a new pane, and in the browser when neither
// is there or works. It returns when the terminal UI in this terminal has closed, or the review is open elsewhere. The
// end of serving, a part of ctx, stops everything but the terminal UI in this terminal, which can still have to show
// how the review ended.
func (o *opener) open(ctx, serving context.Context) {
	msg := o.msg
	switch host, inPane := pane.Detect(os.Getenv); {
	case o.web:
	case o.terminal != nil:
		outcome, err := o.terminal.show(ctx, o.running.URL)
		if errors.Is(err, tui.ErrNotSaved) {
			msg.Warn(uiClosed, "err", err)
			err = nil
		}
		if serving.Err() != nil {
			return
		}
		if err == nil {
			if outcome == tui.Quit {
				msg.Info(uiClosed + "; rvw ends in 10 seconds unless a review page is open")
			}
			return
		}
		msg.Warn("the terminal UI stopped; opening the browser", "err", err)
	case inPane:
		err := o.openPane(serving, host)
		if err == nil || serving.Err() != nil {
			return
		}
		msg.Warn("no terminal UI in a new pane; opening the browser", "err", err)
	}
	msg.Info("to review in a terminal, run rvw attach in this worktree")
	openBrowser(serving, msg, o.running.URL)
}

// openPane runs the terminal UI in a new pane and waits until it is connected. Its command line names the review by
// the ID, because every user can read it and the URL holds the token.
func (o *opener) openPane(ctx context.Context, host pane.Host) error {
	ctx, cancel := context.WithTimeout(ctx, paneLimit)
	defer cancel()
	program, err := os.Executable()
	if err != nil {
		return err
	}
	if err := host.Open(ctx, o.running.Worktree, []string{program, wordAttach, o.running.ID}); err != nil {
		return fmt.Errorf("open a pane: %w", err)
	}
	select {
	case <-o.attached:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("the terminal UI did not start in the new pane: %w", ctx.Err())
	}
}
