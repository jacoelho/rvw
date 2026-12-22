package diffview

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
	"github.com/jacoelho/rvw/internal/worddiff"
)

const noEOL = "\\ No newline at end of file"

// View draws the diff in the size of the last Resize, with its cursor drawn as cursor and the lines of
// inset in the place of the inset.
func (m *Model) View(t theme.Theme, cursor theme.Cursor, inset string) string {
	drawn := strings.Split(inset, "\n")
	lines := make([]string, 0, m.page)
	for i := m.top; i < len(m.rows) && len(lines) < m.page; i++ {
		r, mark := m.rows[i], m.mark(i, cursor)
		switch {
		case r.box():
			lines = append(lines, m.beside(t, r.side, m.box(t, r, mark, drawn)))
		case m.split:
			lines = append(lines, m.pair(t, r, mark))
		default:
			lines = append(lines, m.unified(t, r, mark))
		}
	}
	for len(lines) < m.page {
		lines = append(lines, m.beside(t, New, strings.Repeat(" ", m.boxRow(New))))
	}
	return strings.Join(lines, "\n")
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

// LeftWidth is the width of the old side, side by side. One cell separates it from the new side.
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
		return m.LeftWidth()
	}
	return m.width - m.LeftWidth() - 1
}

// beside completes the row of one side with an empty other side.
func (m *Model) beside(t theme.Theme, side Side, drawn string) string {
	if !m.split {
		return drawn
	}
	border := t.Quiet.Render("│")
	if side == Old {
		return drawn + border + strings.Repeat(" ", m.boxRow(New))
	}
	return strings.Repeat(" ", m.LeftWidth()) + border + drawn
}

// box draws a row of a card or of the inset. The card with the cursor has a heavy border.
func (m *Model) box(t theme.Theme, r row, cursor theme.Cursor, inset []string) string {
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
	numbers := number(line.Old, m.numbers) + number(line.New, m.numbers)
	return m.code(t, line, numbers, change, r.part, m.width, cursor)
}

func (m *Model) pair(t theme.Theme, r row, cursor theme.Cursor) string {
	left := m.LeftWidth()
	border := t.Quiet.Render("│")
	return m.half(t, r, Old, left, cursor) + border + m.half(t, r, New, m.width-left-1, cursor)
}

func (m *Model) half(t theme.Theme, r row, side Side, width int, cursor theme.Cursor) string {
	if side != m.side {
		cursor = theme.CursorNone
	}
	gutter := m.gutter()
	line, change := r.new, theme.Added
	if side == Old {
		line, change = r.old, theme.Deleted
	}
	// The text of a row about both sides is on the old one, and also where the cursor is.
	otherSide := side == New && cursor == theme.CursorNone
	switch r.kind {
	case rowNote, rowGap, rowHidden:
		if otherSide {
			r.text = ""
		}
		return text(t, r.text, t.Quiet, gutter, width, cursor)
	case rowHunk:
		if otherSide {
			r.text = ""
		}
		return text(t, r.text, t.Hunk, gutter, width, cursor)
	case rowNoEOL:
		note := ""
		if line != nil {
			note = noEOL
		}
		return text(t, note, t.Quiet, gutter, width, cursor)
	case rowLine, rowWrap, rowCardHead, rowCardText, rowCardEnd, rowInset:
	}
	if line == nil {
		return text(t, strings.Repeat("╌", max(0, width-gutter-2)), t.Quiet, gutter, width, cursor)
	}
	n := line.New
	if side == Old {
		n = line.Old
	}
	if r.old == r.new {
		change = theme.Unchanged
	}
	return m.code(t, line, number(n, m.numbers-1), change, r.part, width, cursor)
}

// text draws a row that is not code, below the text of the code.
func text(t theme.Theme, s string, base lipgloss.Style, gutter, width int, cursor theme.Cursor) string {
	return t.Row(cursor, base).Render(t.Meter.Fit(cursor.Sign()+strings.Repeat(" ", gutter)+s, width))
}

// room is the cells for the code of a side, after its numbers and its sign.
func (m *Model) room(side Side) int {
	const signs = 4 // of the cursor and of the change, with the spaces around the latter
	switch {
	case !m.split:
		return m.width - 2*m.numbers - signs
	case side == Old:
		return m.LeftWidth() - (m.numbers - 1) - signs
	}
	return m.width - m.LeftWidth() - 1 - (m.numbers - 1) - signs
}

// sinceReview reports whether a line was added after the last review of the file.
func (m *Model) sinceReview(line *reviewapi.Line) bool {
	return line.Old == 0 && slices.ContainsFunc(m.diff.SinceAdded, func(r [2]int) bool { return r[0] <= line.New && line.New <= r[1] })
}

// code draws one row of a line of code after its numbers and its sign, which only the first row has.
func (m *Model) code(t theme.Theme, line *reviewapi.Line, numbers string, change theme.Change, part, width int, cursor theme.Cursor) string {
	sign := " "
	switch change {
	case theme.Added:
		sign = "+"
	case theme.Deleted:
		sign = "-"
	case theme.Unchanged:
	}
	since := " "
	if m.sinceReview(line) {
		since = "▎"
	}
	left := cursor.Sign() + numbers + since + sign + " "
	if part > 0 {
		left = strings.Repeat(" ", t.Meter.Width(left))
	}
	gutter := t.Gutter(cursor, change)
	room := width - t.Meter.Width(left)
	if room <= 0 {
		return gutter.Render(t.Meter.Fit(left, width))
	}
	end := ""
	if !m.wrap && t.Meter.LineWidth(line.Text) > m.left+room {
		room--
		end = t.Row(cursor, t.Quiet).Render("…")
	}
	return gutter.Render(left) + t.Meter.Line(runs(t, line, change, cursor), m.left+part*room, room, t.Line(cursor, change)) + end
}

// runs cuts a line where its syntax or its changed words begin and end.
func runs(t theme.Theme, line *reviewapi.Line, change theme.Change, cursor theme.Cursor) []cells.Run {
	words := worddiff.Bytes(line.Text, line.Words)
	spans := line.Spans
	if len(spans) == 0 {
		spans = reviewapi.Spans{{Text: line.Text}}
	}
	out := make([]cells.Run, 0, len(spans)+2*len(words))
	at := 0
	for _, span := range spans {
		rest := span.Text
		for rest != "" {
			n, style := len(rest), t.Code(cursor, change, span.Class)
			for len(words) > 0 && words[0][1] <= at {
				words = words[1:]
			}
			if len(words) > 0 {
				if from, to := words[0][0], words[0][1]; from <= at {
					n, style = min(n, to-at), t.Word(cursor, change)
				} else {
					n = min(n, from-at)
				}
			}
			out = append(out, cells.Run{Text: rest[:n], Style: style})
			rest, at = rest[n:], at+n
		}
	}
	return out
}

func number(n, width int) string {
	if n == 0 {
		return strings.Repeat(" ", width)
	}
	return fmt.Sprintf("%*d", width, n)
}
