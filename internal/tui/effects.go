package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
)

const (
	// loadingDelay keeps the previous file on the screen while the next one is quick to load.
	loadingDelay = 200 * time.Millisecond
	// pendingInterval is the time between status requests while the server still counts lines.
	pendingInterval = 250 * time.Millisecond
	// loadTries bounds the reads of a review that changes while it is read.
	loadTries = 3
)

// The messages of finished requests. Those about a snapshot carry its generation, and those of a slot
// the number of the request, so that a late reply changes nothing.
type (
	reviewLoaded struct {
		err         error
		arrangement reviewapi.Arrangement
		session     reviewapi.Session
	}
	arrangementLoaded struct {
		err         error
		arrangement reviewapi.Arrangement
		generation  uint64
	}
	fileLoaded struct {
		err     error
		diff    reviewapi.FileDiff
		request int
	}
	statusLoaded struct {
		err    error
		status reviewapi.Status
	}
	loadingShown struct{ request int }
	statusDue    struct{}
	holdEnded    struct{ err error }
)

func (m *root) hold() tea.Cmd {
	return func() tea.Msg { return holdEnded{m.client.Hold(m.reads)} }
}

func (m *root) loadReview() tea.Cmd {
	order := m.order
	return func() tea.Msg {
		var out reviewLoaded
		for range loadTries {
			if out.session, out.err = m.client.Session(m.reads); out.err != nil {
				return out
			}
			out.arrangement, out.err = m.client.At(out.session.Generation).Arrangement(m.reads, order, "")
			if !errors.Is(out.err, reviewclient.ErrSuperseded) {
				return out
			}
		}
		return out
	}
}

func (m *root) loadArrangement() tea.Cmd {
	g, order := m.generation, m.order
	return func() tea.Msg {
		a, err := g.Arrangement(m.reads, order, "")
		return arrangementLoaded{err: err, arrangement: a, generation: g.ID()}
	}
}

func (m *root) loadStatus() tea.Cmd {
	from := m.countsNext
	return func() tea.Msg {
		s, err := m.client.Status(m.reads, from)
		return statusLoaded{err: err, status: s}
	}
}

// loadFile requests a file and cancels the request it replaces.
func (m *root) loadFile(file int) tea.Cmd {
	m.cancelFile()
	ctx, cancel := context.WithCancel(m.reads)
	m.cancelFile = cancel
	m.request++
	m.wanted, m.waiting, m.seek = file, true, 0
	g, request := m.generation, m.request
	return tea.Batch(
		func() tea.Msg {
			d, err := g.File(ctx, file)
			return fileLoaded{err: err, diff: d, request: request}
		},
		tea.Tick(loadingDelay, func(time.Time) tea.Msg { return loadingShown{request} }),
	)
}
