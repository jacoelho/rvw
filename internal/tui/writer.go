package tui

import (
	"context"
	"fmt"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// maxWrites bounds the changes that wait for the server.
const maxWrites = 64

// written is the message of a finished change, or of a finished read of the draft.
type written struct {
	lost error          // kept a change of the human from the server; a read or a refresh that fails loses nothing
	show func() tea.Cmd // runs in Update
}

// saving returns the request of a change that the server answers without a value. In Update, show gets its error.
func saving(change func(context.Context) error, show func(error) tea.Cmd) func(context.Context) written {
	return func(ctx context.Context) written {
		err := change(ctx)
		return written{lost: err, show: func() tea.Cmd { return show(err) }}
	}
}

// writer sends the changes of the draft, and the reads of it, one at a time and in order. So a reply never
// shows an older draft than the reply before it. Only Update uses it, and finish after the last Update.
type writer struct {
	ctx     context.Context
	running func() written // nil when nothing runs
	queue   []func(context.Context) written
}

// add queues a request. It returns false when too many wait.
func (w *writer) add(send func(context.Context) written) (tea.Cmd, bool) {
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
	run := sync.OnceValue(func() written { return send(w.ctx) })
	w.running = run
	return func() tea.Msg { return run() }
}

// finish completes what is running and queued, and calls cancel when that takes longer than limit. Its error is about
// the changes that failed.
func (w *writer) finish(limit time.Duration, cancel context.CancelFunc) error {
	defer time.AfterFunc(limit, cancel).Stop()
	var failed []error
	count := func(w written) {
		if w.lost != nil {
			failed = append(failed, w.lost)
		}
	}
	if w.running != nil {
		count(w.running())
	}
	for _, send := range w.queue {
		count(send(w.ctx))
	}
	if len(failed) == 0 {
		return nil
	}
	return fmt.Errorf("%d of the last changes failed: %w", len(failed), failed[0])
}
