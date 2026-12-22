package ifaceview

import (
	"fmt"
	"slices"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/rows"
)

// role is how a line of the details is drawn.
type role uint8

const (
	roleText role = iota
	roleQuiet
	roleSame // code
	roleBefore
	roleAfter
)

type line struct {
	text string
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
	if len(m.lines) > 0 && m.lines[len(m.lines)-1].text != "" {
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
	m.layReport()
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
	m.laySide("Before", before, reviewapi.Old, r)
	m.laySide("After ", after, reviewapi.New, r)
	m.layCause("Cause · Before", r.OldCause, reviewapi.Old)
	m.layCause("Cause · After ", r.NewCause, reviewapi.New)
	if r.Kind != reviewapi.RowDerived {
		return
	}
	m.space()
	switch {
	case (before == nil || before.File == nil) && (after == nil || after.File == nil):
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
		m.wrap(roleText, c.Note)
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

func (m *Model) laySide(name string, at *reviewapi.InterfaceRange, side reviewapi.Side, r *reviewapi.ReportRow) {
	if at == nil {
		return
	}
	m.place(name, at, side)
	if at.File == nil {
		return
	}
	if !m.quoted || m.quoteOf != quoteOf(r) {
		m.add(roleQuiet, "  Loading…")
		return
	}
	quote, changed := m.quote.New, roleAfter
	if side == reviewapi.Old {
		quote, changed = m.quote.Old, roleBefore
	}
	if m.quoteErr != "" || quote == nil {
		m.add(roleQuiet, "  Could not load the code. "+m.quoteErr)
		return
	}
	for i, code := range quote.Code {
		kind := roleSame
		if i < len(at.Changed) && at.Changed[i] {
			kind = changed
		}
		m.add(kind, code)
	}
	if quote.Note != "" {
		m.add(roleQuiet, "  "+quote.Note)
	}
	m.space()
}

func (m *Model) layCause(name string, at *reviewapi.InterfaceRange, side reviewapi.Side) {
	if at != nil {
		m.place(name, at, side)
	}
}

// place adds the line that names a range, which opens it when its file is part of the review.
func (m *Model) place(name string, at *reviewapi.InterfaceRange, side reviewapi.Side) {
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

// layReport says what the report covers.
func (m *Model) layReport() {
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
		m.open(plural(p.Unchecked, "package")+" not checked", part{query: Query{Filter: reviewapi.FilterUnchecked}})
	}
	if p.Excluded > 0 && m.query.Filter != reviewapi.FilterExcluded {
		m.open("→ "+count(p.Excluded, "directory", "directories")+" excluded", part{query: Query{Filter: reviewapi.FilterExcluded}})
	}
	m.space()
	for _, text := range m.coverage() {
		m.wrap(roleQuiet, text)
	}
}

func (m *Model) coverage() []string {
	p := &m.page
	var out []string
	add := func(n int, text string) {
		if n > 0 {
			out = append(out, text)
		}
	}
	switch p.State {
	case reviewapi.DerivationRunning:
		out = append(out, "Checking changed Go libraries…")
	case reviewapi.DerivationFailed:
		out = append(out, "Analysis failed. "+p.Error)
	case reviewapi.DerivationUnavailable:
		out = append(out, "Unavailable. No packages compared.")
	case reviewapi.DerivationExcluded:
		out = append(out, "No applicable libraries. All candidates excluded.")
	case reviewapi.DerivationNone:
		out = append(out, "No changed Go libraries to compare.")
	case reviewapi.DerivationComplete, reviewapi.DerivationPartial:
		state := "Complete"
		if p.State == reviewapi.DerivationPartial {
			state = "Partial"
		}
		out = append(out, state+" within scope · "+plural(p.Compared, "package")+" compared")
		out = append(out, fmt.Sprintf("%s, %d breaking, %d compatible by apidiff", plural(p.Symbols, "symbol"), p.BreakingSymbols, p.Symbols-p.BreakingSymbols))
		add(p.Diagnostics, fmt.Sprintf("%s, %d breaking", plural(p.Diagnostics, "package diagnostic"), p.Breaking-p.BreakingSymbols))
	}
	add(len(m.seed), fmt.Sprintf("The agent lists %s, %d breaking.", plural(len(m.seed), "change"), m.agentsBreaking()))
	add(len(p.Scope), p.Scope)
	return out
}

func (m *Model) agentsBreaking() int {
	n := 0
	for i := range m.seed {
		if m.seed[i].Impact == reviewapi.ImpactBreaking {
			n++
		}
	}
	return n
}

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
	case after != nil && after.File != nil:
		return Target{File: *after.File, Line: after.Start}, true
	case before != nil && before.File != nil:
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
	if 0 <= at && at < len(m.parts) && len(m.parts) > 0 {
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
