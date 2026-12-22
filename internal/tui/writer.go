package tui

import (
	"cmp"
	"context"
	"fmt"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// maxWrites bounds the changes that wait for the server.
const maxWrites = 64

// reply is the message of a finished request.
type reply interface {
	// lost returns the error that kept a change of the human from the server, or nil.
	lost() error
}

// written wraps the reply of a finished write.
type written struct{ msg reply }

// writer sends the changes of the draft, and the reads of it, one at a time and in order. So a reply never
// shows an older draft than the reply before it. Only Update uses it, and finish after the last Update.
type writer struct {
	ctx     context.Context
	running func() reply // nil when nothing runs
	queue   []func(context.Context) reply
}

// add queues a request. It returns false when too many wait.
func (w *writer) add(send func(context.Context) reply) (tea.Cmd, bool) {
	if len(w.queue) >= maxWrites {
		return nil, false
	}
	w.queue = append(w.queue, send)
	if w.running != nil {
		return nil, true
	}
	return w.next(), true
}

// next starts the first queued request after the one before it ended.
func (w *writer) next() tea.Cmd {
	w.running = nil
	if len(w.queue) == 0 {
		return nil
	}
	send := w.queue[0]
	w.queue = w.queue[1:]
	run := sync.OnceValue(func() reply { return send(w.ctx) })
	w.running = run
	return func() tea.Msg { return written{run()} }
}

// finish completes what is running and queued, and calls cancel when that takes longer than limit. Its error is about
// the changes that failed.
func (w *writer) finish(limit time.Duration, cancel context.CancelFunc) error {
	defer time.AfterFunc(limit, cancel).Stop()
	failed := 0
	var first error
	count := func(r reply) {
		if err := r.lost(); err != nil {
			failed++
			first = cmp.Or(first, err)
		}
	}
	if w.running != nil {
		count(w.running())
	}
	for _, send := range w.queue {
		count(send(w.ctx))
	}
	if failed == 0 {
		return nil
	}
	return fmt.Errorf("%d of the last changes failed: %w", failed, first)
}

func (m commentSaved) lost() error    { return m.err }
func (m commentDeleted) lost() error  { return m.err }
func (m viewedSaved) lost() error     { return m.err }
func (m whitespaceSaved) lost() error { return m.err }
func (m earlierCopied) lost() error   { return m.err }
func (m finishDone) lost() error      { return m.err }
func (m allDeleted) lost() error      { return m.err }
func (m discarded) lost() error       { return m.err }

// A read or a refresh that fails loses nothing.
func (draftLoaded) lost() error { return nil }
func (refreshed) lost() error   { return nil }
