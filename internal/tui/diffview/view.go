package diffview

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

const noEOL = "\\ No newline at end of file"

// View draws the diff in the size of the last Resize, with its cursor drawn as cursor and the lines of
// inset in the place of the inset.
func (m *Model) View(t theme.Theme, cursor theme.Cursor, inset string) string {
	drawn := strings.Split(inset, "\n")
	if m.split {
		return m.splitView(t, cursor, drawn)
	}
	lines := make([]string, 0, m.page)
	for i := m.top; i < len(m.rows) && len(lines) < m.page; i++ {
		r, mark := m.rows[i], m.mark(i, cursor)
		if r.box() {
			lines = append(lines, m.box(t, r, mark, drawn, theme.Unchanged))
		} else {
			lines = append(lines, m.unified(t, r, mark))
		}
	}
	return strings.Join(rows.Fill(lines, m.boxRow(New), m.page), "\n")
}

// mark returns how row i shows the cursor.
func (m *Model) mark(i int, cursor theme.Cursor) theme.Cursor {
	for m.rows[i].kind == rowWrap {
		i--
	}
	if i == m.cursor {
		return cursor
	}
	if !m.selecting || i < min(m.anchor, m.cursor) || i > max(m.anchor, m.cursor) {
		return theme.CursorNone
	}
	if r := m.rows[i]; r.kind != rowLine || r.lines(m.selected).wholeFile() {
		return theme.CursorNone
	}
	return theme.CursorSelected
}

// LeftWidth is the position of the midpoint of the split gutter.
func (m *Model) LeftWidth() int { return (m.width - 1) / 2 }

// gutter is the cells between the sign of the cursor and the text of a row that is not code.
func (m *Model) gutter() int {
	if m.split {
		return m.numbers
	}
	return 2*m.numbers + 1
}

// BoxWidth is the cells that a card or the inset may take.
func (m *Model) BoxWidth() int { return max(0, m.boxRow(Old)-1-m.gutter()) }

// boxRow is the width of a row that belongs to one side.
func (m *Model) boxRow(side Side) int {
	switch {
	case !m.split:
		return max(0, m.width)
	case side == Old:
		return m.LeftWidth() - bridgeWidth/2
	}
	return m.width - m.boxRow(Old) - bridgeWidth
}

// box draws a row of a card or of the inset. The card with the cursor has a heavy border.
func (m *Model) box(t theme.Theme, r row, cursor theme.Cursor, inset []string, origin theme.Change) string {
	width := m.boxRow(r.side)
	left := cursor.Sign() + strings.Repeat(" ", m.gutter())
	if r.kind == rowInset {
		line := ""
		if r.part < len(inset) {
			line = inset[r.part]
		}
		return left + line + strings.Repeat(" ", max(0, width-t.Meter.Width(left)-m.BoxWidth()))
	}
	head, body, end, border := "╭ ", "│ ", "╰", t.Quiet
	if m.rows[m.cursor].card == r.card {
		head, body, end, border = "┏ ", "┃ ", "┗", t.Focus
	}
	edge, style := body, t.Text
	switch r.kind {
	case rowCardHead:
		edge, style = head, t.Strong
	case rowCardEnd:
		edge = end
	case rowCardText, rowNote, rowGap, rowHidden, rowHunk, rowLine, rowWrap, rowNoEOL, rowInset:
	}
	if r.card.comment == nil && style.GetBold() {
		style = t.Quiet
	}
	border, style = t.Underlined(border, origin), t.Underlined(style, origin)
	left += edge
	room := width - t.Meter.Width(left)
	if room <= 0 {
		return t.Row(cursor, border).Render(t.Meter.Fit(left, width))
	}
	return t.Row(cursor, border).Render(left) + t.Row(cursor, style).Render(t.Meter.Fit(r.text, room))
}

func (m *Model) unified(t theme.Theme, r row, cursor theme.Cursor) string {
	gutter := m.gutter()
	switch r.kind {
	case rowNote, rowGap, rowHidden:
		return text(t, r.text, t.Quiet, gutter, m.width, cursor)
	case rowHunk:
		return text(t, r.text, t.Hunk, gutter, m.width, cursor)
	case rowNoEOL:
		return text(t, noEOL, t.Quiet, gutter, m.width, cursor)
	case rowLine, rowWrap, rowCardHead, rowCardText, rowCardEnd, rowInset:
	}
	line, change := r.new, theme.Unchanged
	switch {
	case r.old == nil:
		change = theme.Added
	case r.new == nil:
		line, change = r.old, theme.Deleted
	}
	numbers := theme.Number(line.Old, m.numbers) + theme.Number(line.New, m.numbers)
	return m.code(t, line, numbers, change, r.part, m.width, cursor, New, theme.Unchanged)
}

func (m *Model) splitView(t theme.Theme, cursor theme.Cursor, inset []string) string {
	for i := range m.panes {
		if len(m.panes[i].painted) != m.page {
			m.panes[i].painted = make([]codeRow, m.page)
		}
	}
	bridge := m.bridge(t)
	lines := make([]string, m.page)
	for y := range lines {
		lines[y] = m.half(t, Old, y, cursor, inset) + bridge[y] + m.half(t, New, y, cursor, inset)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) half(t theme.Theme, side Side, y int, cursor theme.Cursor, inset []string) string {
	width := m.boxRow(side)
	i := m.at(y, side)
	if i >= len(m.rows) {
		return strings.Repeat(" ", width)
	}
	r := m.rows[i]
	if side != m.side {
		cursor = theme.CursorNone
	} else {
		cursor = m.mark(i, cursor)
	}
	origin := m.originOn(i, side)
	if r.box() {
		return m.box(t, r, cursor, inset, origin)
	}
	switch r.kind {
	case rowNote, rowGap, rowHidden:
		return text(t, r.text, t.Underlined(t.Quiet, origin), 0, width, cursor)
	case rowHunk:
		return text(t, r.text, t.Underlined(t.Hunk, origin), 0, width, cursor)
	case rowNoEOL:
		return text(t, noEOL, t.Underlined(t.Quiet, origin), 0, width, cursor)
	case rowLine, rowWrap, rowCardHead, rowCardText, rowCardEnd, rowInset:
	}
	// A pane lives for one layout. Scrolling reuses only the overlapping rows.
	slot := &m.panes[side].painted[(m.origin(side)+y)%m.page]
	key := codeKey{logical: i, width: width, left: m.left, meter: t.Meter, palette: t.Palette(), cursor: cursor}
	if slot.key == key {
		return slot.text
	}
	line := r.new
	if side == Old {
		line = r.old
	}
	n := r.lines(side).Start
	drawn := m.code(t, line, theme.Number(n, m.numbers-1), r.paint(side), r.part, width, cursor, side, origin)
	*slot = codeRow{key: key, text: drawn}
	return drawn
}

// originOn returns the change that the other side has alone right after row i.
func (m *Model) originOn(i int, side Side) theme.Change {
	for _, r := range m.rows[i+1:] {
		if r.visibleOn(side) {
			break
		}
		if change := r.paint(side); change != theme.Unchanged {
			return change
		}
	}
	return theme.Unchanged
}

// text draws a row that is not code, below the text of the code.
func text(t theme.Theme, s string, base lipgloss.Style, gutter, width int, cursor theme.Cursor) string {
	return t.Row(cursor, base).Render(t.Meter.Fit(cursor.Sign()+strings.Repeat(" ", gutter)+s, width))
}

// room is the cells for the code of a side, after its numbers and its sign.
func (m *Model) room(side Side) int {
	const signs = 4 // of the cursor and of the change, with the spaces around the latter
	if !m.split {
		return m.width - 2*m.numbers - signs
	}
	return m.boxRow(side) - (m.numbers - 1) - signs
}

// sinceReview reports whether a line was added after the last review of the file.
func (m *Model) sinceReview(line *reviewapi.Line) bool {
	return line.Old == 0 && slices.ContainsFunc(m.diff.SinceAdded, func(r [2]int) bool { return r[0] <= line.New && line.New <= r[1] })
}

// code draws one row of a line of code after its numbers and its sign, which only the first row has.
func (m *Model) code(t theme.Theme, line *reviewapi.Line, numbers string, change theme.Change, part, width int, cursor theme.Cursor, side Side, origin theme.Change) string {
	since := " "
	if m.sinceReview(line) {
		since = "▎"
	}
	left := cursor.Sign() + numbers + since + change.Sign() + " "
	if part > 0 {
		left = strings.Repeat(" ", t.Meter.Width(left))
	}
	gutter := t.Underlined(t.Gutter(cursor, change), origin)
	room := width - t.Meter.Width(left)
	if room <= 0 {
		return gutter.Render(t.Meter.Fit(left, width))
	}
	end := ""
	if !m.wrap && t.Meter.LineWidth(line.Text) > m.left+room {
		room--
		end = t.Row(cursor, t.Quiet).Render("…")
	}
	body := t.Meter.Line(t.Runs(cursor, change, line.Text, line.Spans, line.Words), m.left+part*room, room, t.Line(cursor, change)) + end
	if side == Old {
		sign := " "
		left = strings.Repeat(" ", m.numbers+2)
		if part == 0 {
			sign = cursor.Sign()
			left = " " + change.Sign() + since + numbers
		}
		return t.Gutter(cursor, change).Render(sign) + body + gutter.Render(left)
	}
	return gutter.Render(left) + body
}
