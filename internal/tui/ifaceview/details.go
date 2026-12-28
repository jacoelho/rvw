package ifaceview

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
	"github.com/jacoelho/rvw/internal/worddiff"
)

// role is how a line of the details is drawn.
type role uint8

const (
	roleText role = iota
	roleQuiet
	roleCode
)

type line struct {
	code *codeLine
	text string
	from int // the cell of code that the line starts at
	role role
	part int // of parts, on its first line, or -1
}

// part is something that the details open: a place in a file, or another list.
type part struct {
	target *Target
	query  Query
	line   int // of lines
}

func (m *Model) add(r role, text string) {
	m.lines = append(m.lines, line{text: text, role: r, part: -1})
}

func (m *Model) wrap(r role, text string) {
	for _, l := range m.meter.Wrap(text, max(1, m.width-3)) {
		m.add(r, l)
	}
}

func (m *Model) space() {
	if n := len(m.lines); n > 0 && (m.lines[n-1].role == roleCode || m.lines[n-1].text != "") {
		m.add(roleText, "")
	}
}

func (m *Model) open(text string, p part) {
	p.line = len(m.lines)
	m.lines = append(m.lines, line{text: text, part: len(m.parts)})
	m.parts = append(m.parts, p)
}

// lay builds the lines of the details.
func (m *Model) lay() {
	m.lines, m.parts = nil, nil
	if r, ok := m.row(); ok {
		m.layRow(r)
		m.space()
	}
	m.layNavigation()
}

func (m *Model) layRow(r *reviewapi.ReportRow) {
	c := m.agents(r)
	switch {
	case r.Kind == reviewapi.RowUnchecked, r.Kind == reviewapi.RowExcluded:
		m.wrap(roleText, r.Reason)
		return
	case c != nil:
		m.layAgents(r, c)
	default:
		for _, text := range r.Messages {
			m.wrap(roleText, text)
		}
	}
	m.space()
	before, after := m.ranges(r)
	m.numbers = 0
	for _, at := range []*reviewapi.InterfaceRange{before, after, r.OldCause, r.NewCause} {
		if at != nil {
			m.numbers = max(m.numbers, 1+len(strconv.Itoa(at.End)))
		}
	}
	m.place("Before", before, reviewapi.Old)
	m.place("After ", after, reviewapi.New)
	m.layCode(r, before, after, m.quote.Old, m.quote.New, m.quote.Rows)
	m.place("Cause · Before", r.OldCause, reviewapi.Old)
	m.place("Cause · After ", r.NewCause, reviewapi.New)
	m.layCode(r, r.OldCause, r.NewCause, m.quote.OldCause, m.quote.NewCause, m.quote.CauseRows)
	if r.Kind != reviewapi.RowDerived {
		return
	}
	m.space()
	switch {
	case !changedFile(before) && !changedFile(after):
		m.add(roleQuiet, "Its declaration is outside the changed files.")
	case r.Matches > 0:
		m.open(plural(r.Matches, "change")+" of the agent on these lines", part{query: Query{Filter: reviewapi.FilterMatches, Row: r.Index}})
	case len(m.seed) > 0:
		m.add(roleQuiet, "The agent lists no change on these lines.")
	}
	if r.Package != "" && r.Package != m.query.Package {
		m.open("→ Only package "+r.Package, part{query: Query{Filter: m.narrowed(), Package: r.Package}})
	}
}

// narrowed is the filter for a list of one package, which not every filter has.
func (m *Model) narrowed() reviewapi.ReportFilter {
	if m.query.Filter == reviewapi.FilterBreaking {
		return reviewapi.FilterBreaking
	}
	return reviewapi.FilterAll
}

func (m *Model) layAgents(r *reviewapi.ReportRow, c *reviewapi.InterfaceChange) {
	if c.Note != "" {
		m.wrap(roleText, "Agent · "+c.Note)
	}
	switch {
	case r.Different:
		m.add(roleQuiet, "The agent and rvw judge its impact differently.")
	case r.Kind == reviewapi.RowMatch || m.page.Compared == 0:
	case r.Matches > 0:
		m.add(roleQuiet, "Listed by the agent. rvw found "+plural(r.Matches, "change")+" on these lines.")
	default:
		m.add(roleQuiet, "Listed by the agent. rvw found no change on these lines.")
	}
}

// codeLine is a line of a declaration. An unchanged one has the numbers of the sides that show it.
type codeLine struct {
	text     string
	words    []worddiff.Range
	old, new int
	change   theme.Change
}

// layCode adds the lines of a row before and after the change as a diff.
func (m *Model) layCode(r *reviewapi.ReportRow, before, after *reviewapi.InterfaceRange, oldQuote, newQuote *reviewapi.Quote, lines []reviewapi.QuoteRow) {
	switch {
	case !changedFile(before) && !changedFile(after):
		return
	case !m.quoted || m.quoteOf != quoteOf(r):
		m.add(roleQuiet, "  Loading…")
		return
	case m.quoteErr != "", changedFile(before) && oldQuote == nil, changedFile(after) && newQuote == nil:
		m.add(roleQuiet, "  Could not load the code. "+m.quoteErr)
		return
	}
	m.space()
	room := m.width - m.codeLeft()
	for _, row := range lines {
		code := &codeLine{old: row.Old, new: row.New, words: row.Words}
		if row.New != 0 {
			code.text = newQuote.Code[row.New-after.Start]
			if row.Changed {
				code.change = theme.Added
			}
		} else {
			code.text = oldQuote.Code[row.Old-before.Start]
			if row.Changed {
				code.change = theme.Deleted
			}
		}
		width := m.meter.LineWidth(code.text)
		m.lines = append(m.lines, line{role: roleCode, code: code, part: -1})
		for from := room; room > 0 && from < width; from += room {
			m.lines = append(m.lines, line{role: roleCode, code: code, from: from, part: -1})
		}
	}
	m.layNote("Before", oldQuote)
	m.layNote("After", newQuote)
	if !slices.ContainsFunc(lines, func(l reviewapi.QuoteRow) bool { return l.Changed }) {
		m.add(roleQuiet, "No change on these lines.")
	}
	m.space()
}

// changedFile reports whether a range is in a file of the review, which has its code.
func changedFile(at *reviewapi.InterfaceRange) bool { return at != nil && at.File != nil }

// codeLeft is the cells before the code of a line: the cursor's column, two numbers and the sign.
func (m *Model) codeLeft() int { return 1 + 2*m.numbers + len(" + ") }

func (m *Model) layNote(side string, quote *reviewapi.Quote) {
	if quote != nil && quote.Note != "" {
		m.wrap(roleQuiet, side+": "+quote.Note)
	}
}

// place adds the line that names a range, if there is one. It opens the range when its file is part of the review.
func (m *Model) place(name string, at *reviewapi.InterfaceRange, side reviewapi.Side) {
	if at == nil {
		return
	}
	text := fmt.Sprintf("%s  %s:%d", name, at.Path, at.Start)
	if at.End > at.Start {
		text += fmt.Sprintf("-%d", at.End)
	}
	if at.File == nil {
		m.add(roleQuiet, text+"  in an unchanged file")
		return
	}
	m.open(text, part{target: &Target{File: *at.File, Line: at.Start, Old: side == reviewapi.Old}})
}

func (m *Model) layNavigation() {
	p := &m.page
	switch {
	case m.failed != "":
		m.wrap(roleQuiet, "Could not read this page. "+m.failed)
		return
	case !m.loaded:
		m.add(roleQuiet, "Loading…")
		return
	}
	if m.query.Filter != reviewapi.FilterAll || m.query.Package != "" {
		m.open("→ All changes", part{query: Query{Filter: reviewapi.FilterAll}})
	}
	if p.Unchecked > 0 && m.query.Filter != reviewapi.FilterUnchecked {
		m.open("→ "+notChecked(p.Unchecked), part{query: Query{Filter: reviewapi.FilterUnchecked}})
	}
	unsettled := p.State == reviewapi.DerivationRunning || p.State == reviewapi.DerivationFailed
	if text := noResult(p); text != "" && (unsettled || p.Total == 0) {
		m.wrap(roleQuiet, text)
	}
}

// noResult says why no package was compared, and is empty when some were.
func noResult(p *reviewapi.ReportPage) string {
	switch p.State {
	case reviewapi.DerivationRunning:
		return "Checking changed Go libraries…"
	case reviewapi.DerivationFailed:
		return "Analysis failed. " + p.Error
	case reviewapi.DerivationUnavailable:
		return "Unavailable. No packages compared."
	case reviewapi.DerivationExcluded:
		return "No applicable libraries. All candidates excluded."
	case reviewapi.DerivationNone:
		return "No changed Go libraries to compare."
	case reviewapi.DerivationComplete, reviewapi.DerivationPartial:
	}
	return ""
}

// Coverage describes the whole report, independently of the active page and filter.
func (m *Model) Coverage() []string {
	p := &m.page
	var out []string
	add := func(applies bool, text string) {
		if applies {
			out = append(out, text)
		}
	}
	add(m.failed != "", "Could not read the report. "+m.failed)
	switch p.State {
	case "":
		add(m.failed == "", "Waiting for the report…")
	case reviewapi.DerivationRunning:
		add(m.failed == "", noResult(p))
	case reviewapi.DerivationFailed, reviewapi.DerivationUnavailable, reviewapi.DerivationExcluded, reviewapi.DerivationNone:
		out = append(out, noResult(p))
	case reviewapi.DerivationComplete, reviewapi.DerivationPartial:
		state := "Complete"
		if p.State == reviewapi.DerivationPartial {
			state = "Partial"
		}
		out = append(out, state+" within scope · "+plural(p.Compared, "package")+" compared")
		out = append(out, fmt.Sprintf("%s, %d breaking, %d compatible by apidiff", plural(p.Symbols, "symbol"), p.BreakingSymbols, p.Symbols-p.BreakingSymbols))
		add(p.Diagnostics > 0, fmt.Sprintf("%s, %d breaking", plural(p.Diagnostics, "package diagnostic"), p.Breaking-p.BreakingSymbols))
	}
	add(p.Unchecked > 0, notChecked(p.Unchecked))
	add(p.Excluded > 0, count(p.Excluded, "directory", "directories")+" excluded")
	add(len(m.seed) > 0, fmt.Sprintf("Agent · %s, %d breaking, %d unspecified", plural(len(m.seed), "change"), len(m.agentBreaks), m.unspecified))
	add(p.Scope != "", p.Scope)
	return out
}

func notChecked(n int) string { return plural(n, "package") + " not checked" }

func plural(n int, noun string) string { return count(n, noun, noun+"s") }

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Open opens the part at the cursor of the details. It returns the place of one in a file, and otherwise changes
// the list and returns false.
func (m *Model) Open() (Target, bool) {
	if len(m.parts) == 0 {
		return Target{}, false
	}
	p := m.parts[m.part]
	if p.target == nil {
		m.moved = true
		m.showList(p.query)
		return Target{}, false
	}
	return *p.target, true
}

// OpenRow returns the lines of the row at the cursor of the list, those after the change where it has them.
func (m *Model) OpenRow() (Target, bool) {
	r, ok := m.row()
	if !ok {
		return Target{}, false
	}
	before, after := m.ranges(r)
	switch {
	case changedFile(after):
		return Target{File: *after.File, Line: after.Start}, true
	case changedFile(before):
		return Target{File: *before.File, Line: before.Start, Old: true}, true
	}
	return Target{}, false
}

// Details is the region of the row's parts, for the keys that move in it.
type Details struct{ m *Model }

// Details returns the region on the right.
func (m *Model) Details() Details { return Details{m} }

// Move goes to the next part that opens, and scrolls where there is none.
func (d Details) Move(n int) {
	m := d.m
	at := m.part + n
	if 0 <= at && at < len(m.parts) {
		m.part = at
		m.show()
		return
	}
	d.Scroll(n)
}

// Scroll moves the drawn part of the details by n lines.
func (d Details) Scroll(n int) { d.m.top = d.m.clampTop(d.m.top + n) }

// Page scrolls by n windows.
func (d Details) Page(n int) { d.Scroll(n * max(1, d.m.height-1)) }

// Home goes to the first part.
func (d Details) Home() { d.m.part, d.m.top = 0, 0 }

// End goes to the last part.
func (d Details) End() {
	d.m.part = max(0, len(d.m.parts)-1)
	d.m.top = d.m.clampTop(len(d.m.lines))
}

// Click moves the cursor to the part on a line of the view. It returns false when there is none.
func (d Details) Click(at int) bool {
	at += d.m.top
	i := slices.IndexFunc(d.m.parts, func(p part) bool { return p.line == at })
	if i < 0 {
		return false
	}
	d.m.part = i
	return true
}

func (m *Model) clampTop(top int) int { return max(0, min(top, len(m.lines)-m.height)) }

// show scrolls to the part at the cursor, when it has moved off the screen.
func (m *Model) show() {
	m.top = m.clampTop(m.top)
	if m.part < len(m.parts) && m.part != m.shownPart {
		m.top = m.clampTop(rows.Scroll(m.top, m.parts[m.part].line, m.height, len(m.lines)))
	}
	m.shownPart = m.part
}
