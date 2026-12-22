// Package diffview is the diff of one file in the terminal UI: its cursor, its scrolling and its drawing.
// It knows no keys and asks for nothing.
package diffview

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

type rowKind uint8

const (
	rowNote rowKind = iota
	rowHunk
	rowContext
	rowAdded
	rowDeleted
)

type row struct {
	line *reviewapi.Line // of a context, added or deleted row
	text string          // of a note or a hunk row
	kind rowKind
}

// Model is the diff view. The zero value is empty.
type Model struct {
	rows    []row
	numbers int // cells of one line number, with the space before it
	cursor  int
	top     int
	page    int
}

// minNumbers is the width of a line number column, so that most files have the same one.
const minNumbers = 5

// Show replaces the diff and puts the cursor on its first line. Model keeps d, so the caller must not
// change it.
func (m *Model) Show(f reviewapi.File, d reviewapi.FileDiff) {
	*m = Model{page: m.page, numbers: max(minNumbers, len(strconv.Itoa(max(d.Old.Lines, d.New.Lines)))+1)}
	if d.Kind != reviewapi.KindText {
		for _, text := range describe(f, d) {
			m.note(text)
		}
		return
	}
	if d.Large {
		m.note("Large file: shown without syntax highlighting or context expansion.")
	}
	for i := range d.Hunks {
		h := &d.Hunks[i]
		m.gap(h.GapBefore)
		m.rows = append(m.rows, row{kind: rowHunk, text: h.Header})
		for j := range h.Blocks {
			b := &h.Blocks[j]
			m.lines(rowContext, b.Context)
			m.lines(rowDeleted, b.Del)
			m.lines(rowAdded, b.Add)
		}
	}
	m.gap(d.GapAfter)
	for i, r := range m.rows {
		if r.line != nil {
			m.cursor = i
			break
		}
	}
}

func (m *Model) note(text string) { m.rows = append(m.rows, row{kind: rowNote, text: text}) }

func (m *Model) gap(g *reviewapi.Gap) {
	if g == nil {
		return
	}
	if n := g.To - g.From + 1; n == 1 {
		m.note("⋯ 1 unchanged line")
	} else {
		m.note(fmt.Sprintf("⋯ %d unchanged lines", n))
	}
}

func (m *Model) lines(kind rowKind, lines []reviewapi.Line) {
	for i := range lines {
		m.rows = append(m.rows, row{kind: kind, line: &lines[i]})
		if lines[i].NoEOL {
			m.note("\\ No newline at end of file")
		}
	}
}

func describe(f reviewapi.File, d reviewapi.FileDiff) []string {
	var out []string
	switch d.Kind {
	case reviewapi.KindBinary:
		out = append(out, "Binary file: no line diff.")
	case reviewapi.KindSubmodule:
		out = append(out, "Submodule change: no line diff.")
	case reviewapi.KindModeOnly:
		out = append(out, "Mode change only.")
	case reviewapi.KindUnavailable:
		out = append(out, "Unavailable: a blob of this file is missing from the local object database.")
	case reviewapi.KindText:
	}
	side := func(name, path, mode string, s reviewapi.FileSide) {
		if path == "" {
			return
		}
		text := name + ": " + path
		if mode != "" {
			text += " (mode " + mode + ")"
		}
		if s.Present && d.Kind == reviewapi.KindBinary {
			text += fmt.Sprintf(", %d bytes", s.Size)
		}
		out = append(out, text)
	}
	side("old", f.OldPath, f.OldMode, d.Old)
	side("new", f.NewPath, f.NewMode, d.New)
	return out
}

// Move moves the cursor by n rows.
func (m *Model) Move(n int) { m.cursor = rows.Clamp(m.cursor+n, len(m.rows)) }

// Page moves the cursor by n windows.
func (m *Model) Page(n int) { m.Move(n * max(1, m.page-1)) }

// Home moves the cursor to the first row.
func (m *Model) Home() { m.cursor = 0 }

// End moves the cursor to the last row.
func (m *Model) End() { m.cursor = rows.Clamp(len(m.rows), len(m.rows)) }

// MoveHunk moves the cursor to the start of the next hunk, or of the previous one when step is negative.
// It stays when there is none.
func (m *Model) MoveHunk(step int) {
	for i := m.cursor + step; 0 <= i && i < len(m.rows); i += step {
		if m.rows[i].kind == rowHunk {
			m.cursor = i
			return
		}
	}
}

// Resize sets the number of lines that View draws and keeps the cursor among them.
func (m *Model) Resize(height int) {
	m.page = height
	m.top = rows.Scroll(m.top, m.cursor, height, len(m.rows))
}

// View draws the diff in width cells and the height of the last Resize, with its cursor drawn as cursor.
func (m *Model) View(t theme.Theme, width int, cursor theme.Cursor) string {
	lines := make([]string, 0, m.page)
	for i := m.top; i < len(m.rows) && len(lines) < m.page; i++ {
		mark := theme.CursorNone
		if i == m.cursor {
			mark = cursor
		}
		lines = append(lines, m.line(t, m.rows[i], width, mark))
	}
	for len(lines) < m.page {
		lines = append(lines, strings.Repeat(" ", max(0, width)))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) line(t theme.Theme, r row, width int, cursor theme.Cursor) string {
	gutter := 2*m.numbers + 1
	var left, text string
	sign, base := " ", t.Text
	switch r.kind {
	case rowNote, rowHunk:
		left, text, base = strings.Repeat(" ", gutter), r.text, t.Quiet
	case rowAdded:
		sign = "+"
	case rowDeleted:
		sign = "-"
	case rowContext:
	}
	if r.line != nil {
		left = m.number(r.line.Old) + m.number(r.line.New) + " " + sign + " "
		text = r.line.Text
	}
	left = cursor.Sign() + left
	if width <= len(left) {
		return t.Text.Render(t.Meter.Fit(left, width))
	}
	quiet, style := t.Row(cursor, t.Quiet), t.Row(cursor, base)
	return quiet.Render(left) + t.Meter.Line([]cells.Run{{Text: text, Style: style}}, 0, width-t.Meter.Width(left), lipgloss.NewStyle())
}

func (m *Model) number(n int) string {
	if n == 0 {
		return strings.Repeat(" ", m.numbers)
	}
	return fmt.Sprintf("%*d", m.numbers, n)
}
