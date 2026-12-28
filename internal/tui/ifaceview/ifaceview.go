// Package ifaceview shows the interface changes of a review: the rows of a report on the left, and the parts of
// the row at the cursor on the right. It keeps one page of the report and says which page and which code it
// needs; the caller asks the server for them.
package ifaceview

import (
	"slices"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/rows"
)

// PageRows is the most rows that the view asks for at once.
const PageRows = 40

// Query names a page of the report.
type Query struct {
	Filter  reviewapi.ReportFilter
	Package string
	Row     int // the derived change whose matches FilterMatches asks for
	Offset  int
}

// QuoteOf names the code of a row: of one of the agent's changes, or of one that rvw found.
type QuoteOf struct {
	Agent bool
	Index int
}

// Target is a line of a changed file.
type Target struct {
	File, Line int
	Old        bool
}

// Model is the view. The zero value has no changes.
type Model struct { //nolint:govet // fieldalignment: grouped by what the fields are about; there is one
	seed        []reviewapi.InterfaceChange // the agent's changes, which rows name by index
	agentBreaks []int
	unspecified int

	query  Query
	page   reviewapi.ReportPage
	loaded bool   // page answers a query
	failed string // why there is no page
	at     int    // the row at the cursor, among all that match the filter
	moved  bool   // the human has used the view
	list   rows.Window

	quoteOf  QuoteOf
	quoted   bool // quote or quoteErr answers quoteOf
	quote    reviewapi.InterfaceQuote
	quoteErr string

	meter         cells.Meter
	width, height int // of the details
	lines         []line
	parts         []part
	part          int // of parts, at the cursor of the details
	shownPart     int // that the details last scrolled to
	top           int
	numbers       int // the cells of a line number
}

// Reset shows the changes of another snapshot, before the report on it has come.
func (m *Model) Reset(seed []reviewapi.InterfaceChange) {
	list := m.list
	*m = Model{seed: seed, list: list, query: Query{Filter: reviewapi.FilterAll}}
	for i, c := range seed {
		switch c.Impact {
		case reviewapi.ImpactBreaking:
			m.agentBreaks = append(m.agentBreaks, i)
		case "":
			m.unspecified++
		case reviewapi.ImpactAdditive, reviewapi.ImpactCompatible:
		}
	}
}

// NeedsRefresh reports whether a status poll can replace a failed or provisional page.
func (m *Model) NeedsRefresh(state reviewapi.DerivationState) bool {
	return m.failed != "" || m.page.State == reviewapi.DerivationRunning && state != reviewapi.DerivationRunning
}

// Query returns the page that the view needs. Once Show has it, Query names the same page.
func (m *Model) Query() Query { return m.query }

// Quote returns the code that the row at the cursor needs, and false when it needs none.
func (m *Model) Quote() (QuoteOf, bool) {
	r, ok := m.row()
	if !ok {
		return QuoteOf{}, false
	}
	before, after := m.ranges(r)
	if !changedFile(before) && !changedFile(after) && !changedFile(r.OldCause) && !changedFile(r.NewCause) {
		return QuoteOf{}, false
	}
	return quoteOf(r), r.Kind != reviewapi.RowDiagnostic
}

func quoteOf(r *reviewapi.ReportRow) QuoteOf {
	return QuoteOf{Index: r.Index, Agent: r.Kind != reviewapi.RowDerived}
}

// Show shows the page that q asked for, unless the view needs another one now. A report that is complete
// has other rows than one that is not, so the first complete one shows the agent's change at the cursor again.
func (m *Model) Show(q Query, page reviewapi.ReportPage) {
	if q != m.query {
		return
	}
	was, had := m.row()
	ended := m.loaded && m.page.State == reviewapi.DerivationRunning && page.State != reviewapi.DerivationRunning
	m.page, m.loaded, m.failed = page, true, ""
	if ended && q.Filter == reviewapi.FilterAll && had && m.moved && was.Kind == reviewapi.RowAgent && page.Compared > 0 {
		index := was.Index
		m.showList(Query{Filter: reviewapi.FilterAgent, Offset: max(0, index-PageRows/2)})
		m.at = index
		return
	}
	m.at = rows.Clamp(m.at, page.Total)
	if _, ok := m.row(); !ok && page.Total > 0 {
		m.query.Offset = m.at
	}
}

// Fail says why a page did not come. The next query is another one, or the caller asks again.
func (m *Model) Fail(reason string) { m.loaded, m.failed = false, reason }

// ShowQuote shows the code of a row, or why it did not come.
func (m *Model) ShowQuote(of QuoteOf, quote reviewapi.InterfaceQuote, failed string) {
	m.quoteOf, m.quoted, m.quote, m.quoteErr = of, true, quote, failed
}

// Count returns the number of changes, and false while it is not known.
func (m *Model) Count() (int, bool) {
	if !m.loaded {
		return len(m.seed), false
	}
	return m.page.All, true
}

func (m *Model) row() (*reviewapi.ReportRow, bool) {
	i := m.at - m.page.Offset
	if !m.loaded || i < 0 || i >= len(m.page.Rows) {
		return nil, false
	}
	return &m.page.Rows[i], true
}

// ranges returns the lines of a row before and after the change.
func (m *Model) ranges(r *reviewapi.ReportRow) (before, after *reviewapi.InterfaceRange) {
	if c := m.agents(r); c != nil {
		return c.Old, c.New
	}
	return r.Old, r.New
}

// agents returns the agent's change that a row stands for, or nil.
func (m *Model) agents(r *reviewapi.ReportRow) *reviewapi.InterfaceChange {
	if r.Kind != reviewapi.RowAgent && r.Kind != reviewapi.RowMatch || r.Index >= len(m.seed) {
		return nil
	}
	return &m.seed[r.Index]
}

// Move moves the cursor of the list by n rows. A row of another page changes Query.
func (m *Model) Move(n int) { m.goTo(m.at + n) }

func (m *Model) goTo(at int) {
	m.moved = true
	total := m.total()
	at = rows.Clamp(at, total)
	if at == m.at {
		return
	}
	forward := at > m.at
	m.at, m.part, m.top = at, 0, 0
	if _, ok := m.row(); ok || !m.loaded {
		return
	}
	if m.page.State == reviewapi.DerivationRunning && m.seedOrder() {
		m.query.Filter = reviewapi.FilterAgent
	}
	m.query.Offset = at
	if !forward {
		m.query.Offset = max(0, at-PageRows+1)
	}
}

func (m *Model) total() int {
	if !m.loaded {
		return m.at + 1
	}
	return m.page.Total
}

// Page moves the cursor by n windows.
func (m *Model) Page(n int) { m.Move(n * max(1, m.list.Height()-1)) }

// Home moves the cursor to the first row.
func (m *Model) Home() { m.goTo(0) }

// End moves the cursor to the last row.
func (m *Model) End() { m.goTo(m.total() - 1) }

// Scroll moves the drawn part of the list by n rows, until the cursor moves.
func (m *Model) Scroll(n int) { m.list.Scroll(n) }

// Click moves the cursor to the row on a line of the list. It returns false when there is none.
func (m *Model) Click(line int) bool {
	i, ok := m.list.At(line)
	if ok {
		m.goTo(m.page.Offset + i)
	}
	return ok
}

// showList shows the first rows of another list.
func (m *Model) showList(q Query) {
	m.loaded = m.loaded && q == m.query
	m.query = q
	m.at, m.part, m.top = q.Offset, 0, 0
}

// NotCompared returns how many packages could not be compared and how many directories were left out.
func (m *Model) NotCompared() (unchecked, excluded int) { return m.page.Unchecked, m.page.Excluded }

// ShowUnchecked lists packages that could not be compared.
func (m *Model) ShowUnchecked() { m.showList(Query{Filter: reviewapi.FilterUnchecked}) }

// ShowExcluded lists directories excluded from the comparison.
func (m *Model) ShowExcluded() { m.showList(Query{Filter: reviewapi.FilterExcluded}) }

// NextFilter shows all changes, the breaking ones or the agent's, in turn.
func (m *Model) NextFilter() {
	m.moved = true
	order := []reviewapi.ReportFilter{reviewapi.FilterAll, reviewapi.FilterBreaking, reviewapi.FilterAgent}
	next := order[(slices.Index(order, m.query.Filter)+1)%len(order)]
	if next == reviewapi.FilterBreaking && m.page.Compared == 0 {
		next = reviewapi.FilterAgent
	}
	q := Query{Filter: next, Package: m.query.Package}
	if next == reviewapi.FilterAgent {
		q.Package = ""
	}
	m.showList(q)
}

// NextBreaking goes to the next breaking change, or to the previous one when step is negative. It returns false
// when nothing says which changes are breaking.
func (m *Model) NextBreaking(step int) bool {
	m.moved = true
	if m.loaded && m.page.Compared == 0 {
		return m.nextBreakingOfAgent(step)
	}
	if m.query.Filter != reviewapi.FilterBreaking {
		m.showList(Query{Filter: reviewapi.FilterBreaking, Package: m.query.Package})
		return true
	}
	m.Move(step)
	return true
}

func (m *Model) seedOrder() bool {
	return m.query.Filter == reviewapi.FilterAgent ||
		m.query.Filter == reviewapi.FilterAll && m.query.Package == "" && m.page.Symbols+m.page.Diagnostics == 0
}

// nextBreakingOfAgent goes by the agent's own marks, which are all there is without a comparison.
func (m *Model) nextBreakingOfAgent(step int) bool {
	if !m.seedOrder() {
		return false
	}
	i, _ := slices.BinarySearch(m.agentBreaks, m.at+max(step, 0))
	if step < 0 {
		i--
	}
	if i < 0 || i >= len(m.agentBreaks) {
		return false
	}
	m.goTo(m.agentBreaks[i])
	return true
}

func breaking(r *reviewapi.ReportRow, c *reviewapi.InterfaceChange) bool {
	return r.Verdict == reviewapi.VerdictBreaking || c != nil && c.Impact == reviewapi.ImpactBreaking
}

// Resize sets the lines of the list, and the cells and lines of the details.
func (m *Model) Resize(meter cells.Meter, width, height int) {
	m.meter, m.width, m.height = meter, width, height
	m.list.Follow(max(0, m.at-m.page.Offset), height, len(m.page.Rows))
	m.lay()
	m.part = rows.Clamp(m.part, len(m.parts))
	m.show()
}
