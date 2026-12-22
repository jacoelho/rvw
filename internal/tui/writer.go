package tui

import (
	"context"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// maxWrites bounds the changes that wait for the server.
const maxWrites = 64

// written wraps the message of a finished write.
type written struct{ msg tea.Msg }

// writer sends the changes of the draft, and the reads of it, one at a time and in order. So a reply never
// shows an older draft than the reply before it. Only Update uses it, and finish after the last Update.
type writer struct {
	ctx     context.Context
	running func() tea.Msg // nil when nothing runs
	queue   []func(context.Context) tea.Msg
}

// add queues a request. It returns false when too many wait.
func (w *writer) add(send func(context.Context) tea.Msg) (tea.Cmd, bool) {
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
	run := sync.OnceValue(func() tea.Msg { return written{send(w.ctx)} })
	w.running = run
	return run
}

// finish completes what is running and queued, and calls cancel when that takes longer than limit.
func (w *writer) finish(limit time.Duration, cancel context.CancelFunc) {
	defer time.AfterFunc(limit, cancel).Stop()
	if w.running != nil {
		w.running()
	}
	for _, send := range w.queue {
		send(w.ctx)
	}
}
