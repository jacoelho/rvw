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

	"github.com/jacoelho/rvw/internal/tui"
)

// notesKept bounds the messages kept while the terminal UI is on the screen.
const notesKept = 1 << 20

// restoreLimit is how long an exit at the second signal waits for the terminal UI to give the terminal back.
const restoreLimit = 3 * time.Second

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
	t.printErr = t.result.release()
	return outcome, err
}

// waitClosed waits a limited time for the UI to give the terminal back.
func (t *startTerminal) waitClosed() {
	select {
	case <-t.closed:
	case <-time.After(restoreLimit):
	}
}

// openReview shows the review at url to the human: in the terminal t when there is one, otherwise or when that fails
// in the browser. It returns when the terminal UI has closed or the browser was asked. The end of serving, a part of
// ctx, stops the request to the browser but not the terminal UI, which can still have to show how the review ended.
func openReview(ctx, serving context.Context, msg *slog.Logger, t *startTerminal, url string) {
	if t != nil {
		outcome, err := t.show(ctx, url)
		if serving.Err() != nil {
			return
		}
		if err == nil {
			if outcome == tui.Quit {
				msg.Info("the terminal UI was closed; rvw ends in 10 seconds unless a review page is open")
			}
			return
		}
		msg.Warn("the terminal UI stopped; opening the browser", "err", err)
	}
	msg.Info("to review in a terminal, run rvw attach in this worktree")
	openBrowser(serving, msg, url)
}
