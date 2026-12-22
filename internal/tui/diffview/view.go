package diffview

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
	"github.com/jacoelho/rvw/internal/worddiff"
)

const noEOL = "\\ No newline at end of file"

// View draws the diff in the size of the last Resize, with its cursor drawn as cursor.
func (m *Model) View(t theme.Theme, cursor theme.Cursor) string {
	lines := make([]string, 0, m.page)
	for i := m.top; i < len(m.rows) && len(lines) < m.page; i++ {
		mark := theme.CursorNone
		if i == m.cursor {
			mark = cursor
		}
		if m.split {
			lines = append(lines, m.pair(t, m.rows[i], mark))
		} else {
			lines = append(lines, m.unified(t, m.rows[i], mark))
		}
	}
	for len(lines) < m.page {
		empty := strings.Repeat(" ", max(0, m.width))
		if m.split {
			left := m.LeftWidth()
			empty = strings.Repeat(" ", left) + t.Quiet.Render("│") + strings.Repeat(" ", m.width-left-1)
		}
		lines = append(lines, empty)
	}
	return strings.Join(lines, "\n")
}

// LeftWidth is the width of the old side, side by side. One cell separates it from the new side.
func (m *Model) LeftWidth() int { return (m.width - 1) / 2 }

func (m *Model) unified(t theme.Theme, r row, cursor theme.Cursor) string {
	gutter := 2*m.numbers + 1
	switch r.kind {
	case rowNote:
		return text(t, r.text, t.Quiet, gutter, m.width, cursor)
	case rowHunk:
		return text(t, r.text, t.Hunk, gutter, m.width, cursor)
	case rowNoEOL:
		return text(t, noEOL, t.Quiet, gutter, m.width, cursor)
	case rowLine:
	}
	line, change := r.new, theme.Unchanged
	switch {
	case r.old == nil:
		change = theme.Added
	case r.new == nil:
		line, change = r.old, theme.Deleted
	}
	numbers := number(line.Old, m.numbers) + number(line.New, m.numbers)
	return code(t, line, numbers, change, m.width, cursor)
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
	gutter := m.numbers
	line, change := r.new, theme.Added
	if side == Old {
		line, change = r.old, theme.Deleted
	}
	switch r.kind {
	case rowNote:
		if side == New {
			r.text = ""
		}
		return text(t, r.text, t.Quiet, gutter, width, cursor)
	case rowHunk:
		if side == New {
			r.text = ""
		}
		return text(t, r.text, t.Hunk, gutter, width, cursor)
	case rowNoEOL:
		note := ""
		if line != nil {
			note = noEOL
		}
		return text(t, note, t.Quiet, gutter, width, cursor)
	case rowLine:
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
	return code(t, line, number(n, m.numbers-1), change, width, cursor)
}

// text draws a row that is not code, below the text of the code.
func text(t theme.Theme, s string, base lipgloss.Style, gutter, width int, cursor theme.Cursor) string {
	return t.Row(cursor, base).Render(t.Meter.Fit(cursor.Sign()+strings.Repeat(" ", gutter)+s, width))
}

// code draws a line of code after its numbers and its sign.
func code(t theme.Theme, line *reviewapi.Line, numbers string, change theme.Change, width int, cursor theme.Cursor) string {
	sign := " "
	switch change {
	case theme.Added:
		sign = "+"
	case theme.Deleted:
		sign = "-"
	case theme.Unchanged:
	}
	left := cursor.Sign() + numbers + " " + sign + " "
	gutter := t.Gutter(cursor, change)
	room := width - t.Meter.Width(left)
	if room <= 0 {
		return gutter.Render(t.Meter.Fit(left, width))
	}
	return gutter.Render(left) + t.Meter.Line(runs(t, line, change, cursor), 0, room, t.Line(cursor, change))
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
