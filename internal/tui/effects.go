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

// begin cancels the request before it.
func (r *read) begin(reads context.Context) (context.Context, int) {
	r.stop()
	ctx, cancel := context.WithCancel(reads)
	r.cancel, r.waiting = cancel, true
	return ctx, r.number
}

// stop cancels the request, whose reply is late from now on.
func (r *read) stop() {
	if r.cancel != nil {
		r.cancel()
	}
	r.cancel, r.waiting = nil, false
	r.number++
}

// awaits reports whether the reply with a number is still to come.
func (r *read) awaits(number int) bool { return r.waiting && number == r.number }

// ends takes the reply with a number. It returns false when that is late.
func (r *read) ends(number int) bool {
	if number != r.number {
		return false
	}
	if r.cancel != nil {
		r.cancel()
	}
	r.cancel, r.waiting = nil, false
	return true
}

// The messages of finished requests. Those about a snapshot carry its generation, and those of a read its
// number.
type (
	reviewLoaded struct {
		err         error
		order       reviewapi.Order // of the arrangement
		arrangement reviewapi.Arrangement
		session     reviewapi.Session
	}
	arrangementLoaded struct {
		err         error
		filter      string
		arrangement reviewapi.Arrangement
		request     int
	}
	fileLoaded struct {
		err     error
		diff    reviewapi.FileDiff
		request int
	}
	contextLoaded struct {
		err     error
		lines   []reviewapi.Line
		to      diffview.Lines // where the cursor goes, or no line
		request int
	}
	symbolsLoaded struct {
		err     error
		symbols reviewapi.Symbols
		request int
	}
	definitionsLoaded struct {
		err     error
		found   reviewapi.Definitions
		request int
	}
	codeLoaded struct {
		err     error
		lines   []reviewapi.Line
		request int
	}
	filesFound struct {
		err     error
		files   []reviewapi.RankedFile
		request int
	}
	matchesFound struct {
		err     error
		found   reviewapi.SearchResult
		request int
	}
	pageLoaded struct {
		err     error
		query   ifaceview.Query
		page    reviewapi.ReportPage
		request int
	}
	quoteLoaded struct {
		err     error
		quote   reviewapi.InterfaceQuote
		of      ifaceview.QuoteOf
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
	ctx, request := m.rowsRead.begin(m.reads)
	g, order, filter := m.generation, m.order, m.filter
	return func() tea.Msg {
		a, err := g.Arrangement(ctx, order, filter)
		return arrangementLoaded{err: err, arrangement: a, filter: filter, request: request}
	}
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
	ctx, request := m.fileRead.begin(m.reads)
	m.wanted, m.seek = file, seek{}
	g, q := m.generation, reviewclient.FileQuery{File: file, Scope: m.scopeOf(file), MarkWhitespace: m.session.HideWhitespace}
	return tea.Batch(
		func() tea.Msg {
			d, err := g.File(ctx, q)
			return fileLoaded{err: err, diff: d, request: request}
		},
		tea.Tick(loadingDelay, func(time.Time) tea.Msg { return loadingShown{request} }),
	)
}

// loadContext requests lines that the shown diff leaves out, and then goes to a line, if to is one.
func (m *root) loadContext(from, until int, to diffview.Lines) tea.Cmd {
	ctx, request := m.contextRead.begin(m.reads)
	g, file, scope := m.generation, m.shown, m.file.Scope
	return func() tea.Msg {
		c, err := g.Context(ctx, file, scope, from, until)
		return contextLoaded{err: err, lines: c.Lines, to: to, request: request}
	}
}

// loadSymbols requests the changed declarations of the shown file.
func (m *root) loadSymbols() tea.Cmd {
	m.symbols.list = reviewapi.Symbols{}
	ctx, request := m.symbolsRead.begin(m.reads)
	g, file, scope := m.generation, m.shown, m.file.Scope
	return func() tea.Msg {
		s, err := g.Symbols(ctx, file, scope)
		return symbolsLoaded{err: err, symbols: s, request: request}
	}
}

// find requests what the search window asks for.
func (m *root) find() tea.Cmd {
	ask, text := m.search.Request()
	if ask == palette.AskNothing {
		m.searchRead.stop()
		return nil
	}
	ctx, request := m.searchRead.begin(m.reads)
	g, order := m.generation, m.order
	if ask == palette.AskFiles {
		return func() tea.Msg {
			found, err := g.Files(ctx, text, order)
			return filesFound{err: err, files: found.Files, request: request}
		}
	}
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return matchesFound{err: ctx.Err(), request: request}
		case <-time.After(typingDelay):
		}
		found, err := g.Search(ctx, text)
		return matchesFound{err: err, found: found, request: request}
	}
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
		ctx, request := m.pageRead.begin(m.reads)
		page = func() tea.Msg {
			rq := reviewclient.ReportQuery{Filter: q.Filter, Package: q.Package, Offset: q.Offset, Limit: ifaceview.PageRows}
			if q.Filter == reviewapi.FilterMatches {
				rq.Row = &q.Row
			}
			p, err := g.Report(ctx, rq)
			return pageLoaded{err: err, page: p, query: q, request: request}
		}
	}
	if of, ok := m.changes.Quote(); ok && m.view == viewInterface && (!m.quoteAsked || of != m.quoteOf) {
		m.quoteAsked, m.quoteOf = true, of
		ctx, request := m.quoteRead.begin(m.reads)
		quote = func() tea.Msg {
			load := g.DerivedQuote
			if of.Agent {
				load = g.InterfaceQuote
			}
			q, err := load(ctx, of.Index)
			return quoteLoaded{err: err, quote: q, of: of, request: request}
		}
	}
	return tea.Batch(page, quote)
}
