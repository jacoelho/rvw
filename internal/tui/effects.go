package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/ifaceview"
	"github.com/jacoelho/rvw/internal/tui/palette"
)

const (
	// loadingDelay keeps the previous file on the screen while the next one is quick to load.
	loadingDelay = 200 * time.Millisecond
	// typingDelay keeps a search of the contents from starting at every letter.
	typingDelay = 200 * time.Millisecond
	// pendingInterval is the time between status requests while the server still counts lines.
	pendingInterval = 250 * time.Millisecond
	// derivingInterval is the time between status requests while rvw still compares the interfaces.
	derivingInterval = time.Second
	// loadTries bounds the reads of a review that changes while it is read.
	loadTries = 3
)

// read is a request that a newer one replaces, such as the one for the file to show. Its reply carries the
// number, so that a late one changes nothing.
type read struct {
	cancel  context.CancelFunc
	number  int
	waiting bool
}

// ask sends a request in the place of the one before it. In Update, show gets the reply, unless that is late.
func ask[T any](m *root, r *read, load func(context.Context) (T, error), show func(T, error) tea.Cmd) tea.Cmd {
	r.stop()
	ctx, cancel := context.WithCancel(m.reads)
	r.cancel, r.waiting = cancel, true
	number := r.number
	return func() tea.Msg {
		reply, err := load(ctx)
		return replied{to: r, number: number, show: func() tea.Cmd { return show(reply, err) }}
	}
}

// whenSlow calls show in Update when the reply to the last request takes longer than loadingDelay.
func (r *read) whenSlow(show func()) tea.Cmd {
	number := r.number
	return tea.Tick(loadingDelay, func(time.Time) tea.Msg { return slow{to: r, number: number, show: show} })
}

// stop cancels the request, whose reply is late from now on.
func (r *read) stop() {
	if r.cancel != nil {
		r.cancel()
	}
	r.cancel, r.waiting = nil, false
	r.number++
}

type (
	// replied is the reply to a read with a number.
	replied struct {
		to     *read
		show   func() tea.Cmd
		number int
	}
	// slow says that the read with a number has taken longer than loadingDelay.
	slow struct {
		to     *read
		show   func()
		number int
	}
	reviewLoaded struct {
		err         error
		order       reviewapi.Order // of the arrangement
		arrangement reviewapi.Arrangement
		session     reviewapi.Session
	}
	statusLoaded struct {
		err    error
		status reviewapi.Status
	}
	statusDue struct{}
	holdEnded struct{ err error }
)

func (m *root) hold() tea.Cmd {
	return func() tea.Msg { return holdEnded{m.client.Hold(m.reads)} }
}

func (m *root) loadReview() tea.Cmd {
	order := m.order
	return func() tea.Msg {
		out := reviewLoaded{order: order}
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

// loadRows requests the rows of the list in the chosen order, with the files that the filter leaves.
func (m *root) loadRows() tea.Cmd {
	g, order, filter := m.generation, m.order, m.filter
	return ask(m, &m.rowsRead,
		func(ctx context.Context) (reviewapi.Arrangement, error) { return g.Arrangement(ctx, order, filter) },
		func(a reviewapi.Arrangement, err error) tea.Cmd { return m.showRows(filter, a, err) })
}

func (m *root) loadStatus() tea.Cmd {
	q := reviewclient.StatusQuery{Counts: m.countsNext, HasWhitespace: m.whitespaceDone, Check: m.countsDone}
	return func() tea.Msg {
		s, err := m.client.Status(m.reads, q)
		return statusLoaded{err: err, status: s}
	}
}

// loadFile requests a file, which puts the cursor on its first line unless seek is set after it.
func (m *root) loadFile(file int) tea.Cmd {
	m.contextRead.stop()
	m.wanted, m.seek = file, seek{}
	g, q := m.generation, reviewclient.FileQuery{File: file, Scope: m.scopeOf(file), MarkWhitespace: m.session.HideWhitespace}
	load := ask(m, &m.fileRead, func(ctx context.Context) (reviewapi.FileDiff, error) { return g.File(ctx, q) }, m.showFile)
	return tea.Batch(load, m.fileRead.whenSlow(func() { m.showNoFile(loadingText) }))
}

// loadContext requests lines that the shown diff leaves out, and then goes to a line, if to is one.
func (m *root) loadContext(from, until int, to diffview.Lines) tea.Cmd {
	g, file, scope := m.generation, m.shown, m.file.Scope
	return ask(m, &m.contextRead,
		func(ctx context.Context) (reviewapi.ContextLines, error) {
			return g.Context(ctx, file, scope, from, until)
		},
		func(c reviewapi.ContextLines, err error) tea.Cmd { return m.showContext(to, c.Lines, err) })
}

// loadSymbols requests the changed declarations of the shown file.
func (m *root) loadSymbols() tea.Cmd {
	m.symbols.list = reviewapi.Symbols{}
	g, file, scope := m.generation, m.shown, m.file.Scope
	return ask(m, &m.symbolsRead,
		func(ctx context.Context) (reviewapi.Symbols, error) { return g.Symbols(ctx, file, scope) }, m.showSymbols)
}

// find requests what the search window asks for.
func (m *root) find() tea.Cmd {
	wants, text := m.search.Request()
	g, order := m.generation, m.order
	switch wants {
	case palette.AskNothing:
		m.searchRead.stop()
		return nil
	case palette.AskFiles:
		return ask(m, &m.searchRead,
			func(ctx context.Context) (reviewapi.Files, error) { return g.Files(ctx, text, order) }, m.showFiles)
	case palette.AskContent:
	}
	return ask(m, &m.searchRead, func(ctx context.Context) (reviewapi.SearchResult, error) {
		select {
		case <-ctx.Done():
			return reviewapi.SearchResult{}, ctx.Err()
		case <-time.After(typingDelay):
		}
		return g.Search(ctx, text)
	}, m.showMatches)
}

// loadChanges requests what the interface view needs and has not asked for: a page of the report, and the code
// of the row at its cursor.
func (m *root) loadChanges() tea.Cmd {
	if !m.loaded || m.has()&hasInterface == 0 {
		return nil
	}
	g := m.generation
	var page, quote tea.Cmd
	if q := m.changes.Query(); !m.pageAsked || q != m.pageOf {
		m.pageAsked, m.pageOf = true, q
		rq := reviewclient.ReportQuery{Filter: q.Filter, Package: q.Package, Offset: q.Offset, Limit: ifaceview.PageRows}
		if q.Filter == reviewapi.FilterMatches {
			rq.Row = &q.Row
		}
		page = ask(m, &m.pageRead,
			func(ctx context.Context) (reviewapi.ReportPage, error) { return g.Report(ctx, rq) },
			func(p reviewapi.ReportPage, err error) tea.Cmd { return m.showPage(q, p, err) })
	}
	if of, ok := m.changes.Quote(); ok && m.view == viewInterface && (!m.quoteAsked || of != m.quoteOf) {
		m.quoteAsked, m.quoteOf = true, of
		load := g.DerivedQuote
		if of.Agent {
			load = g.InterfaceQuote
		}
		quote = ask(m, &m.quoteRead,
			func(ctx context.Context) (reviewapi.InterfaceQuote, error) { return load(ctx, of.Index) },
			func(quote reviewapi.InterfaceQuote, err error) tea.Cmd { return m.showQuote(of, quote, err) })
	}
	return tea.Batch(page, quote)
}
