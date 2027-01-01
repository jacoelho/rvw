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
	earlier   []Earlier
	context   map[int]*reviewapi.Line // lines of gaps, by their number on the new side
	unhidden  map[int]bool            // hunks of only whitespace that the user has opened, by index
	inset     *Inset
	rows      []row
	bands     []band
	panes     [2]pane
	numbers   int // cells of one line number, with the space before it
	cursor    int
	departed  int // the row that the cursor left when it changed sides
	landed    int // the row where it then arrived
	anchor    int // the row where the selection starts
	top       int
	width     int
	page      int
	left      int // the first cell of the code on the screen
	meter     cells.Meter
	wrap      bool
	wanted    bool // the user chose side by side
	split     bool // the rows are side by side
	selecting bool
	side      Side
	chosen    Side // the side for the next file, also when this one has no code there
	selected  Side
}

// Earlier is a comment of an earlier review.
type Earlier struct {
	ID          string
	Title, Text string
	At          Lines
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
	m.diff, m.notes, m.comments, m.earlier, m.inset, m.selecting = d, nil, nil, nil, nil, false
	m.context, m.unhidden, m.left = make(map[int]*reviewapi.Line), make(map[int]bool), 0
	if d.Kind != reviewapi.KindText {
		m.notes = describe(f, d)
	}
	m.numbers = max(minNumbers, len(strconv.Itoa(max(d.Old.Lines, d.New.Lines)))+1)
	m.side = m.chosen
	m.lay()
	m.cursor, m.top = m.nextLine(0), 0
	m.scroll()
}

// SetComments replaces the comments of the file. Their order is that of the cards below one line. Model
// keeps list, so the caller must not change it.
func (m *Model) SetComments(list []reviewapi.Comment) {
	if len(list) > 0 || len(m.comments) > 0 {
		m.relay(func() { m.comments = list })
	}
}

// SetEarlier replaces the comments of earlier reviews, which stand before the others below one line. Model
// keeps list, so the caller must not change it.
func (m *Model) SetEarlier(list []Earlier) {
	if len(list) > 0 || len(m.earlier) > 0 {
		m.relay(func() { m.earlier = list })
	}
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
	card string
	row  row // the row, or the one above its card
	part int
	nth  int // the position of that row among those of the diff
}

func (m *Model) placeOf(i int) place {
	p := place{nth: -1}
	if i >= len(m.rows) {
		return p
	}
	if r := m.rows[i]; r.card != nil {
		p.card, p.part = r.card.id, r.part
	}
	for _, r := range m.rows[:i+1] {
		if !r.box() {
			p.nth, p.row = p.nth+1, r
		}
	}
	return p
}

// find returns the row of a place. When its card is gone, that is the row above it.
func (m *Model) find(p place) int {
	if p.card != "" {
		if i := m.index(func(r row) bool { return r.card != nil && r.card.id == p.card }); i >= 0 {
			for p.part > 0 && i+1 < len(m.rows) && m.rows[i+1].card == m.rows[i].card && m.rows[i+1].kind != rowCardEnd {
				i, p.part = i+1, p.part-1
			}
			return i
		}
	}
	at := -1
	switch p.row.kind {
	case rowLine, rowWrap, rowNoEOL:
		first, second := p.row.new, p.row.old
		if m.side == Old {
			first, second = second, first
		}
		for _, line := range []*reviewapi.Line{second, first} {
			if i := m.index(func(r row) bool { return r.kind == rowLine && line != nil && (r.old == line || r.new == line) }); i >= 0 {
				at = i
			}
		}
	case rowHunk, rowHidden:
		at = m.index(func(r row) bool { return r.startsHunk() && r.hunk == p.row.hunk })
	case rowGap:
		at = m.index(func(r row) bool {
			return r.kind == rowGap && r.gap.To >= p.row.gap.From || r.kind == rowLine && r.new != nil && r.new.New >= p.row.gap.From
		})
	case rowNote, rowCardHead, rowCardText, rowCardEnd, rowInset:
	}
	if at >= 0 {
		return at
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

// findRow is find for a row where the cursor does not rest, such as the end of a card.
func (m *Model) findRow(p place, was row) int {
	i := m.find(p)
	if !was.continues() && was.kind != rowNoEOL {
		return i
	}
	for i+1 < len(m.rows) && (m.rows[i].kind != was.kind || m.rows[i].part < was.part) {
		if next := m.rows[i+1]; !next.continues() && (next.kind != rowNoEOL || was.kind != rowNoEOL) {
			break
		}
		i++
	}
	return i
}

func (m *Model) index(want func(row) bool) int { return slices.IndexFunc(m.rows, want) }

// relay builds the rows again after change. The cursor and the selection stay on what they are on. The cursor
// keeps its height in the window, except side by side, where the first row stays: the cursor's height does not
// say how far the other side has scrolled through lines that only it has.
func (m *Model) relay(change func()) {
	above, cursor, anchor := m.rank(m.cursor, m.side)-m.origin(m.side), m.placeOf(m.cursor), m.placeOf(m.anchor)
	split, top := m.split, m.placeOf(m.top)
	switched, departed := m.cursor == m.landed, m.placeOf(m.departed)
	var first row
	if m.top < len(m.rows) {
		first = m.rows[m.top]
	}
	change()
	m.lay()
	m.cursor, m.anchor = m.find(cursor), m.find(anchor)
	if switched && m.split {
		m.departed, m.landed = m.find(departed), m.cursor
	}
	if split && m.split {
		m.top = m.findRow(top, first)
	} else {
		m.placeTop(m.cursor, above, m.side)
	}
	m.scroll()
}

// Move moves the cursor by n rows. It passes the further rows of a wrapped line and, side by side, the cards
// of the other side.
func (m *Model) Move(n int) {
	step := 1
	if n < 0 {
		step = -1
	}
	from := m.logical(m.rank(m.cursor, m.side)+n, m.side)
	to := from
	for 0 <= to && to < len(m.rows) && m.passes(m.rows[to]) {
		to += step
	}
	if to < 0 || to >= len(m.rows) {
		for to = from; to != m.cursor && m.passes(m.rows[to]); {
			to -= step
		}
	}
	m.cursor = to
	m.scroll()
}

// headOf returns the row where the cursor rests for row i.
func (m *Model) headOf(i int) int {
	for m.rows[i].continues() {
		i--
	}
	return i
}

func (m *Model) passes(r row) bool {
	return r.continues() || m.split && !r.visibleOn(m.side)
}

// Page moves the cursor by n windows.
func (m *Model) Page(n int) { m.Move(n * max(1, m.page-1)) }

// Home moves the cursor to the first row.
func (m *Model) Home() { m.Move(-len(m.rows)) }

// End moves the cursor to the last row.
func (m *Model) End() {
	m.side = m.sideWithCode(m.side)
	m.Move(len(m.rows))
}

// MoveHunk moves the cursor to the start of the next hunk, or of the previous one when step is negative, and
// shows as much of the hunk as fits. It stays when there is none.
func (m *Model) MoveHunk(step int) {
	if !m.moveTo(step, row.startsHunk) {
		return
	}
	end := m.cursor + 1
	for end < len(m.rows) && !m.rows[end].startsHunk() && m.rows[end].kind != rowGap {
		end++
	}
	for _, s := range []Side{Old, New} {
		if !m.shows(m.cursor, s) || m.rank(end, s)-m.origin(s) > m.page {
			m.top = m.cursor
		}
	}
	m.scroll()
}

// MoveComment moves the cursor to the next comment, or to the previous one when step is negative. It returns
// false, and stays, when there is none.
func (m *Model) MoveComment(step int) bool {
	at := ""
	if c, ok := m.Comment(); ok {
		at = c.ID
	}
	return m.moveTo(step, func(r row) bool { return r.commentHead() && r.card.id != at })
}

// EnterComments moves the cursor to the first comment, or to the last one when step is negative.
func (m *Model) EnterComments(step int) {
	was := m.cursor
	m.cursor = -1
	if step < 0 {
		m.cursor = len(m.rows)
	}
	if !m.moveTo(step, func(r row) bool { return r.commentHead() }) {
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
	if i := slices.IndexFunc(m.rows, func(r row) bool { return r.commentHead() && r.card.id == id }); i >= 0 {
		m.goTo(i)
	}
}

// Comment returns the comment at the cursor.
func (m *Model) Comment() (reviewapi.Comment, bool) {
	if c := m.cardAt(); c != nil && c.comment != nil {
		return *c.comment, true
	}
	return reviewapi.Comment{}, false
}

// Earlier returns the ID of the comment of an earlier review at the cursor.
func (m *Model) Earlier() (string, bool) {
	if c := m.cardAt(); c != nil && c.comment == nil {
		return c.id, true
	}
	return "", false
}

func (m *Model) cardAt() *card {
	if len(m.rows) == 0 {
		return nil
	}
	return m.rows[m.cursor].card
}

// Lines returns the lines that a comment written now is about: the selected ones, those of the card at the
// cursor, or the line at the cursor. It returns false when the cursor is on neither, and on the old side of
// the changes since a review, whose lines are not those of the change.
func (m *Model) Lines() (Lines, bool) {
	if len(m.rows) == 0 {
		return Lines{}, false
	}
	r := m.rows[m.cursor]
	if m.selecting {
		from, to := m.rows[m.anchor].lines(m.selected).Start, r.lines(m.selected).Start
		return Lines{Start: min(from, to), End: max(from, to), Side: m.selected}, true
	}
	at := r.lines(m.sideOf(r))
	if r.card != nil {
		at = r.card.at
	}
	return at, m.takes(at) && (r.card != nil || !at.wholeFile())
}

func (m *Model) takes(at Lines) bool {
	return at.wholeFile() || at.Side == New || m.diff.Scope != reviewapi.ScopeSince
}

// Line returns the line at the cursor, and false when the cursor is on none.
func (m *Model) Line() (Lines, bool) {
	if len(m.rows) == 0 {
		return Lines{}, false
	}
	at := m.rows[m.cursor].lines(m.sideOf(m.rows[m.cursor]))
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
	if r.kind != rowLine || r.lines(side).wholeFile() || !m.takes(r.lines(side)) {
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
	if len(m.rows) == 0 || m.page <= 0 {
		m.top = 0
		return
	}
	if m.cursor != m.landed {
		m.departed, m.landed = 0, 0
	}
	if m.split {
		// A side without code would hold the cursor while the file goes on beside it.
		if !m.rows[m.cursor].box() {
			m.side = m.sideWithCode(m.side)
		}
		if !m.rows[m.cursor].visibleOn(m.side) {
			m.cursor = m.logical(m.rank(m.cursor, m.side), m.side)
		}
		m.cursor = m.headOf(m.cursor)
	}
	first, focus, last := m.cursor, m.cursor, m.cursor
	for last+1 < len(m.rows) && m.rows[last+1].continues() {
		last++
	}
	if at, ok := m.insetRow(); ok {
		first, focus, last = at, at+m.inset.Focus, at+m.inset.Rows-1
	}
	for _, i := range []int{last, first, focus} {
		m.keepVisible(i)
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
	if m.split && m.rows[at].side == New {
		x += m.boxRow(Old) + bridgeWidth
	}
	s := m.rows[at].side
	return x, m.rank(at, s) - m.origin(s)
}

// ToggleSplit changes between the unified view and side by side. A view that is too narrow stays unified
// and keeps the choice.
func (m *Model) ToggleSplit() {
	m.wanted = !m.wanted
	m.fit()
}

// Split reports whether the sides are shown beside each other.
func (m *Model) Split() bool { return m.split }

// ToggleWrap changes between lines that go on in the next row and lines that end at the edge.
func (m *Model) ToggleWrap() {
	m.relay(func() { m.wrap, m.left = !m.wrap, 0 })
}

// Sideways scrolls the code by n cells, as far as the lines on the screen go. Wrapped lines do not scroll.
func (m *Model) Sideways(n int) {
	if m.wrap {
		return
	}
	most := 0
	for _, side := range []Side{Old, New} {
		for y := range m.page {
			i := m.at(y, side)
			if i >= len(m.rows) {
				break
			}
			r := m.rows[i]
			line := r.new
			if side == Old {
				line = r.old
			}
			if r.kind == rowLine && line != nil {
				most = max(most, m.meter.LineWidth(line.Text)-m.room(side))
			}
		}
	}
	m.left = max(0, min(m.left+n, max(most, m.left)))
}

// Side returns the side that has the cursor side by side.
func (m *Model) Side() Side { return m.side }

// HasCode reports whether a side shows a line of code side by side.
func (m *Model) HasCode(s Side) bool { return m.panes[s].code }

// sideWithCode returns s, or the other side when only that one has code.
func (m *Model) sideWithCode(s Side) Side {
	if other := Old + New - s; !m.HasCode(s) && m.HasCode(other) {
		return other
	}
	return s
}

// SetSide moves the cursor to a side, unless only the other one has code. From a card of the other side it goes
// to the row above. From a line that the side does not have it goes to the next row, and the way back leads to
// that line.
func (m *Model) SetSide(s Side) {
	m.chosen = s
	from := m.cursor
	s = m.sideWithCode(s)
	if s != m.side && m.cursor == m.landed {
		m.cursor = m.departed
	}
	m.side = s
	for m.split && m.cursor > 0 && m.rows[m.cursor].box() && m.rows[m.cursor].side != s {
		m.cursor--
	}
	m.scroll()
	if m.cursor != from {
		m.departed, m.landed = from, m.cursor
	}
}

// Resize sets the cells and lines that View draws, and what measures them. It keeps the cursor on the screen.
func (m *Model) Resize(meter cells.Meter, width, height int) {
	if meter == m.meter && width == m.width && height == m.page {
		return
	}
	m.page = height
	if meter != m.meter || width != m.width {
		m.meter, m.width = meter, width
		if m.wrap || len(m.comments)+len(m.earlier) > 0 {
			m.relay(func() {})
		}
	}
	m.fit()
	m.scroll()
}

// Scroll moves the view by n rows. The cursor stays in it, except while lines are selected or there is an
// inset.
func (m *Model) Scroll(n int) {
	if m.split {
		if len(m.rows) > 0 && m.page > 0 {
			m.wheel(n)
		}
		return
	}
	m.top = max(0, min(m.top+n, len(m.rows)-m.page))
	if in := max(m.top, min(m.cursor, m.top+m.page-1)); in != m.cursor && !m.selecting && m.inset == nil {
		m.Move(in - m.cursor)
	}
}

// Click drops the selection and moves the cursor to the cell x, y of the view. It returns true on the number
// of a line that a selection can start at.
func (m *Model) Click(x, y int) bool {
	m.EndSelection()
	if y < 0 || y >= m.page {
		return false
	}
	side := m.side
	number := x <= m.gutter()
	if m.split {
		left := m.boxRow(Old)
		switch {
		case x < left:
			side = Old
			number = x > left-m.numbers
		case x >= left+bridgeWidth:
			side = New
			number = x-left-bridgeWidth <= m.gutter()
		default:
			return false
		}
	}
	i := m.at(y, side)
	if i >= len(m.rows) {
		return false
	}
	i = m.headOf(i)
	r := m.rows[i]
	if m.split {
		m.side, m.chosen = side, side
	}
	m.goTo(i)
	at := r.lines(m.sideOf(r))
	return r.kind == rowLine && !at.wholeFile() && m.takes(at) && number
}

// Drag selects the lines from the cursor of the last Click to line y of the view. Above and below the view it
// scrolls by one row.
func (m *Model) Drag(y int) {
	to := m.logical(m.origin(m.side)+max(-1, min(y, m.page)), m.side)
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
			if r := m.rows[m.cursor]; m.selecting {
				m.side = m.selected
			} else if r.box() {
				m.side = r.side
			} else if at, ok := m.Line(); ok && (r.old == nil || r.new == nil) {
				m.side = at.Side
			}
		}
		m.relay(func() { m.split = split })
	}
}
