// Package diffview is the diff of one file in the terminal UI: its cursor, its scrolling and its drawing.
// It knows no keys and asks for nothing.
package diffview

import (
	"fmt"
	"strconv"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/rows"
)

type rowKind uint8

const (
	rowNote rowKind = iota
	rowHunk
	rowLine
	rowNoEOL
)

// row is a row of the view. A row of the unified view holds one line: a context line is both old and
// new, and a changed line is only one. Side by side, a row holds the line of each side.
type row struct {
	old, new *reviewapi.Line // of a line, and of the line that a no-end-of-line row is about
	text     string          // of a note or a hunk row
	kind     rowKind
}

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
	diff    reviewapi.FileDiff
	notes   []string // instead of the diff, when the file has no lines to show
	rows    []row
	numbers int // cells of one line number, with the space before it
	cursor  int
	top     int
	width   int
	page    int
	wanted  bool // the user chose side by side
	split   bool // the rows are side by side
	side    Side
}

// minNumbers is the width of a line number column, so that most files have the same one.
const minNumbers = 5

// Show replaces the diff and puts the cursor on its first line. Model keeps d, so the caller must not
// change it.
func (m *Model) Show(f reviewapi.File, d reviewapi.FileDiff) {
	m.diff, m.notes = d, nil
	if d.Kind != reviewapi.KindText {
		m.notes = describe(f, d)
	}
	m.numbers = max(minNumbers, len(strconv.Itoa(max(d.Old.Lines, d.New.Lines)))+1)
	m.lay()
	m.cursor, m.top = m.nextLine(0), 0
	m.scroll()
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

// lay builds the rows for the current layout.
func (m *Model) lay() {
	m.rows = nil
	for _, text := range m.notes {
		m.note(text)
	}
	if m.notes != nil {
		return
	}
	if m.diff.Large {
		m.note("Large file: shown without syntax highlighting or context expansion.")
	}
	for i := range m.diff.Hunks {
		h := &m.diff.Hunks[i]
		m.gap(h.GapBefore)
		m.rows = append(m.rows, row{kind: rowHunk, text: h.Header})
		for j := range h.Blocks {
			m.block(&h.Blocks[j])
		}
	}
	m.gap(m.diff.GapAfter)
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

func (m *Model) block(b *reviewapi.Block) {
	for i := range b.Context {
		m.line(&b.Context[i], &b.Context[i])
	}
	if !m.split {
		for i := range b.Del {
			m.line(&b.Del[i], nil)
		}
		for i := range b.Add {
			m.line(nil, &b.Add[i])
		}
		return
	}
	for i := range max(len(b.Del), len(b.Add)) {
		var before, after *reviewapi.Line
		if i < len(b.Del) {
			before = &b.Del[i]
		}
		if i < len(b.Add) {
			after = &b.Add[i]
		}
		m.line(before, after)
	}
}

func (m *Model) line(before, after *reviewapi.Line) {
	m.rows = append(m.rows, row{kind: rowLine, old: before, new: after})
	if before != nil && !before.NoEOL {
		before = nil
	}
	if after != nil && !after.NoEOL {
		after = nil
	}
	if before != nil || after != nil {
		m.rows = append(m.rows, row{kind: rowNoEOL, old: before, new: after})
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
func (m *Model) Move(n int) {
	m.cursor = rows.Clamp(m.cursor+n, len(m.rows))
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
	for i := m.cursor + step; 0 <= i && i < len(m.rows); i += step {
		if m.rows[i].kind == rowHunk {
			m.Move(i - m.cursor)
			return
		}
	}
}

func (m *Model) scroll() { m.top = rows.Scroll(m.top, m.cursor, m.page, len(m.rows)) }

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

// SetSide moves the cursor to a side.
func (m *Model) SetSide(s Side) { m.side = s }

// Resize sets the cells and lines that View draws and keeps the cursor among them.
func (m *Model) Resize(width, height int) {
	m.width, m.page = width, height
	m.fit()
	m.scroll()
}

// fit builds the rows again when the layout changes. The cursor stays on its line, on the focused side
// first.
func (m *Model) fit() {
	split := m.wanted && m.width >= splitWidth
	if split == m.split {
		return
	}
	m.split = split
	if len(m.rows) == 0 {
		return
	}
	at := m.rows[m.nextLine(m.cursor)]
	above := m.cursor - m.top
	m.lay()
	first, second := at.new, at.old
	if m.side == Old {
		first, second = second, first
	}
	m.cursor = m.find(first, m.find(second, rows.Clamp(m.cursor, len(m.rows))))
	m.top = m.cursor - above
	m.scroll()
}

func (m *Model) find(line *reviewapi.Line, otherwise int) int {
	if line == nil {
		return otherwise
	}
	for i, r := range m.rows {
		if r.old == line || r.new == line {
			return i
		}
	}
	return otherwise
}
