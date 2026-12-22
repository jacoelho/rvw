// Package diffview is the diff of one file in the terminal UI, with the comments between its lines: its
// cursor, its selection, its scrolling and its drawing. It knows no keys and asks for nothing.
package diffview

import (
	"slices"
	"strconv"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/rows"
)

// Side is a side of the diff.
type Side uint8

// The sides.
const (
	New Side = iota
	Old
)

// splitWidth is the narrowest view that shows the sides beside each other.
const splitWidth = 100

// Model is the diff view. The zero value is empty.
type Model struct {
	diff      reviewapi.FileDiff
	notes     []string // instead of the diff, when the file has no lines to show
	comments  []reviewapi.Comment
	inset     *Inset
	rows      []row
	numbers   int // cells of one line number, with the space before it
	cursor    int
	anchor    int // the row where the selection starts
	top       int
	width     int
	page      int
	meter     cells.Meter
	wanted    bool // the user chose side by side
	split     bool // the rows are side by side
	selecting bool
	side      Side
	selected  Side
}

// Inset is a box between the rows that the caller draws, such as an editor.
type Inset struct {
	Replaces string // the ID of the comment whose card it takes the place of
	At       Lines
	Rows     int
	Focus    int // the row of the box to keep on the screen
}

// minNumbers is the width of a line number column, so that most files have the same one.
const minNumbers = 5

// Show replaces the diff, without comments, and puts the cursor on its first line. Model keeps d, so the
// caller must not change it.
func (m *Model) Show(f reviewapi.File, d reviewapi.FileDiff) {
	m.diff, m.notes, m.comments, m.inset, m.selecting = d, nil, nil, nil, false
	if d.Kind != reviewapi.KindText {
		m.notes = describe(f, d)
	}
	m.numbers = max(minNumbers, len(strconv.Itoa(max(d.Old.Lines, d.New.Lines)))+1)
	m.lay()
	m.cursor, m.top = m.nextLine(0), 0
	m.scroll()
}

// SetComments replaces the comments of the file. Their order is that of the cards below one line. Model
// keeps list, so the caller must not change it.
func (m *Model) SetComments(list []reviewapi.Comment) {
	m.relay(func() { m.comments = list })
}

// SetInset makes room for a box and keeps it on the screen, or removes it when in is nil.
func (m *Model) SetInset(in *Inset) {
	if in == m.inset || (in != nil && m.inset != nil && *in == *m.inset) {
		return
	}
	if in != nil && m.inset != nil && in.Rows == m.inset.Rows && in.At == m.inset.At && in.Replaces == m.inset.Replaces {
		m.inset = in
		m.scroll()
		return
	}
	m.relay(func() { m.inset = in })
}

// nextLine returns the first row from i on that is a line, and i when there is none.
func (m *Model) nextLine(i int) int {
	for j := i; j < len(m.rows); j++ {
		if m.rows[j].kind == rowLine {
			return j
		}
	}
	return rows.Clamp(i, len(m.rows))
}

// place is what a row is about, so that it can be found among other rows.
type place struct {
	comment string
	line    row // the row's line, or the next one
	part    int
	nth     int // the row's position among those of the diff
	split   bool
}

func (m *Model) placeOf(i int) place {
	p := place{nth: -1, split: m.split}
	if i >= len(m.rows) {
		return p
	}
	if r := m.rows[i]; r.comment != nil {
		p.comment, p.part = r.comment.ID, r.part
	}
	for _, r := range m.rows[:i+1] {
		if !r.box() {
			p.nth++
		}
	}
	for i > 0 && m.rows[i].box() {
		i--
	}
	p.line = m.rows[m.nextLine(i)]
	return p
}

// find returns the row of a place. When its card is gone, that is the row above it.
func (m *Model) find(p place) int {
	if p.comment != "" {
		if i := slices.IndexFunc(m.rows, func(r row) bool { return r.comment != nil && r.comment.ID == p.comment }); i >= 0 {
			for p.part > 0 && i+1 < len(m.rows) && m.rows[i+1].comment == m.rows[i].comment {
				i, p.part = i+1, p.part-1
			}
			return i
		}
	}
	if p.split != m.split {
		first, second := p.line.new, p.line.old
		if m.side == Old {
			first, second = second, first
		}
		for _, line := range []*reviewapi.Line{first, second} {
			if i := slices.IndexFunc(m.rows, func(r row) bool { return r.kind == rowLine && line != nil && (r.old == line || r.new == line) }); i >= 0 {
				return i
			}
		}
	}
	nth := -1
	for i, r := range m.rows {
		if !r.box() {
			nth++
		}
		if nth == max(0, p.nth) {
			return i
		}
	}
	return 0
}

// relay builds the rows again after change. The cursor and the selection stay on what they are on, at the
// same height in the window.
func (m *Model) relay(change func()) {
	above, cursor, anchor := m.cursor-m.top, m.placeOf(m.cursor), m.placeOf(m.anchor)
	change()
	m.lay()
	m.cursor, m.anchor = m.find(cursor), m.find(anchor)
	m.top = m.cursor - above
	m.scroll()
}

// Move moves the cursor by n rows. Side by side, it passes the cards of the other side.
func (m *Model) Move(n int) {
	step := 1
	if n < 0 {
		step = -1
	}
	to := rows.Clamp(m.cursor+n, len(m.rows))
	for ; 0 <= to && to < len(m.rows); to += step {
		if !m.split || !m.rows[to].box() || m.rows[to].side == m.side {
			m.cursor = to
			break
		}
	}
	m.scroll()
}

// Page moves the cursor by n windows.
func (m *Model) Page(n int) { m.Move(n * max(1, m.page-1)) }

// Home moves the cursor to the first row.
func (m *Model) Home() { m.Move(-len(m.rows)) }

// End moves the cursor to the last row.
func (m *Model) End() { m.Move(len(m.rows)) }

// MoveHunk moves the cursor to the start of the next hunk, or of the previous one when step is negative.
// It stays when there is none.
func (m *Model) MoveHunk(step int) {
	m.moveTo(step, func(r row) bool { return r.kind == rowHunk })
}

// MoveComment moves the cursor to the next comment, or to the previous one when step is negative. It returns
// false, and stays, when there is none.
func (m *Model) MoveComment(step int) bool {
	at := ""
	if c, ok := m.Comment(); ok {
		at = c.ID
	}
	return m.moveTo(step, func(r row) bool { return r.kind == rowCardHead && r.comment.ID != at })
}

// EnterComments moves the cursor to the first comment, or to the last one when step is negative.
func (m *Model) EnterComments(step int) {
	was := m.cursor
	m.cursor = -1
	if step < 0 {
		m.cursor = len(m.rows)
	}
	if !m.moveTo(step, func(r row) bool { return r.kind == rowCardHead }) {
		m.cursor = was
	}
}

func (m *Model) moveTo(step int, want func(row) bool) bool {
	for i := m.cursor + step; 0 <= i && i < len(m.rows); i += step {
		if want(m.rows[i]) {
			m.goTo(i)
			return true
		}
	}
	return false
}

func (m *Model) goTo(i int) {
	if m.rows[i].box() {
		m.side = m.rows[i].side
	}
	m.cursor = i
	m.scroll()
}

// GoToComment moves the cursor to a comment, if the view has it.
func (m *Model) GoToComment(id string) {
	if i := slices.IndexFunc(m.rows, func(r row) bool { return r.kind == rowCardHead && r.comment.ID == id }); i >= 0 {
		m.goTo(i)
	}
}

// Comment returns the comment at the cursor.
func (m *Model) Comment() (reviewapi.Comment, bool) {
	if len(m.rows) == 0 || m.rows[m.cursor].comment == nil {
		return reviewapi.Comment{}, false
	}
	return *m.rows[m.cursor].comment, true
}

// Lines returns the lines that a comment written now is about: the selected ones, those of the card at the
// cursor, or the line at the cursor. It returns false when the cursor is on neither.
func (m *Model) Lines() (Lines, bool) {
	if len(m.rows) == 0 {
		return Lines{}, false
	}
	r := m.rows[m.cursor]
	if m.selecting {
		from, to := m.rows[m.anchor].lines(m.selected).Start, r.lines(m.selected).Start
		return Lines{Start: min(from, to), End: max(from, to), Side: m.selected}, true
	}
	if r.comment != nil {
		return linesOf(r.comment), true
	}
	at := r.lines(m.sideOf(r))
	return at, !at.wholeFile()
}

// sideOf returns the side that the cursor means on a row.
func (m *Model) sideOf(r row) Side {
	if m.split {
		return m.side
	}
	if r.new == nil {
		return Old
	}
	return New
}

// Select starts a selection at the line of the cursor. It returns false when the cursor is on none.
func (m *Model) Select() bool {
	if len(m.rows) == 0 || m.rows[m.cursor].box() {
		return false
	}
	r := m.rows[m.cursor]
	side := m.sideOf(r)
	if r.kind != rowLine || r.lines(side).wholeFile() {
		return false
	}
	m.selecting, m.anchor, m.selected = true, m.cursor, side
	return true
}

// Selecting reports whether lines are being selected.
func (m *Model) Selecting() bool { return m.selecting }

// Extend moves the end of the selection by one line of its side.
func (m *Model) Extend(step int) {
	m.moveTo(step, func(r row) bool { return r.kind == rowLine && !r.lines(m.selected).wholeFile() })
}

// EndSelection drops the selection and leaves the cursor.
func (m *Model) EndSelection() { m.selecting = false }

// scroll keeps the cursor on the screen, or the inset while there is one.
func (m *Model) scroll() {
	first, focus, last := m.cursor, m.cursor, m.cursor
	if at, ok := m.insetRow(); ok {
		first, focus, last = at, at+m.inset.Focus, at+m.inset.Rows-1
	}
	for _, i := range []int{last, first, focus} {
		m.top = rows.Scroll(m.top, i, m.page, len(m.rows))
	}
}

func (m *Model) insetRow() (int, bool) {
	if m.inset == nil {
		return 0, false
	}
	i := slices.IndexFunc(m.rows, func(r row) bool { return r.kind == rowInset })
	return i, i >= 0
}

// InsetAt returns the cell of the view where the inset's first row starts. The row may be above the view.
func (m *Model) InsetAt() (x, y int) {
	at, ok := m.insetRow()
	if !ok {
		return 0, 0
	}
	x = 1 + m.gutter()
	if m.split && m.inset.At.Side == New {
		x += m.LeftWidth() + 1
	}
	return x, at - m.top
}

// ToggleSplit changes between the unified view and side by side. A view that is too narrow stays unified
// and keeps the choice.
func (m *Model) ToggleSplit() {
	m.wanted = !m.wanted
	m.fit()
}

// Split reports whether the sides are shown beside each other.
func (m *Model) Split() bool { return m.split }

// Side returns the side that has the cursor side by side.
func (m *Model) Side() Side { return m.side }

// SetSide moves the cursor to a side. From a card of the other side it goes to the row above.
func (m *Model) SetSide(s Side) {
	m.side = s
	for m.split && m.cursor > 0 && m.rows[m.cursor].box() && m.rows[m.cursor].side != s {
		m.cursor--
	}
	m.scroll()
}

// Resize sets the cells and lines that View draws, and what measures them. It keeps the cursor on the screen.
func (m *Model) Resize(meter cells.Meter, width, height int) {
	if meter == m.meter && width == m.width && height == m.page {
		return
	}
	m.page = height
	if meter != m.meter || width != m.width {
		m.meter, m.width = meter, width
		if len(m.comments) > 0 {
			m.relay(func() {})
		}
	}
	m.fit()
	m.scroll()
}

// Scroll moves the view by n rows. The cursor stays in it, except while lines are selected or there is an
// inset.
func (m *Model) Scroll(n int) {
	m.top = max(0, min(m.top+n, len(m.rows)-m.page))
	if in := max(m.top, min(m.cursor, m.top+m.page-1)); in != m.cursor && !m.selecting && m.inset == nil {
		m.Move(in - m.cursor)
	}
}

// Click drops the selection and moves the cursor to the cell x, y of the view. It returns true on the number
// of a line that a selection can start at.
func (m *Model) Click(x, y int) bool {
	m.EndSelection()
	i := m.top + y
	if y < 0 || y >= m.page || i >= len(m.rows) {
		return false
	}
	r := m.rows[i]
	if m.split && !r.box() {
		m.side = Old
		if x > m.LeftWidth() {
			m.side, x = New, x-m.LeftWidth()-1
		}
	}
	m.goTo(i)
	return r.kind == rowLine && !r.lines(m.sideOf(r)).wholeFile() && x <= m.gutter()
}

// Drag selects the lines from the cursor of the last Click to line y of the view. Above and below the view it
// scrolls by one row.
func (m *Model) Drag(y int) {
	to := rows.Clamp(m.top+max(-1, min(y, m.page)), len(m.rows))
	if to == m.cursor || !m.selecting && !m.Select() {
		return
	}
	step := 1
	if to < m.cursor {
		step = -1
	}
	at := m.cursor
	for i := at; i != to+step; i += step {
		if r := m.rows[i]; r.kind == rowLine && !r.lines(m.selected).wholeFile() {
			at = i
		}
	}
	m.goTo(at)
}

// fit builds the rows again when the layout changes. The cursor stays on its line, on the focused side
// first.
func (m *Model) fit() {
	if split := m.wanted && m.width >= splitWidth; split != m.split {
		if split && len(m.rows) > 0 {
			if r := m.rows[m.cursor]; r.box() {
				m.side = r.side
			} else if at, ok := m.Lines(); ok && at.Side == Old {
				m.side = Old
			}
		}
		m.relay(func() { m.split = split })
	}
}
