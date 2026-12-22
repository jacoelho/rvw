// Package composer is the editor for a comment's text in the terminal UI: a box with a title, the text and
// a notice. It knows no keys but those that edit text, and saves nothing.
package composer

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/textedit"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

const (
	minText = 3
	// frame is the rows of the box around the text and the notice.
	frame = 2
	// maxBytes is more than the server accepts in a comment, so it only bounds a paste.
	maxBytes = 1 << 16
)

// Model is the editor.
type Model struct {
	text   *textedit.Text
	title  string
	start  string
	notice string
	shown  []string     // the notice, in lines
	lines  []cells.Span // of the text, as wrapped
	window rows.Window
	meter  cells.Meter
	width  int
	goal   int // the cell that moves up and down keep to, or -1
}

// spaces replaces the tabs of text.
func spaces(text string) string {
	return strings.ReplaceAll(text, "\t", strings.Repeat(" ", cells.TabWidth))
}

// New returns an editor with the cursor at the end of text. Tabs in text, and in a paste, become spaces.
func New(title, text string) *Model {
	text = spaces(text)
	m := &Model{text: textedit.New(text, maxBytes), title: title, start: text, goal: -1}
	m.wrap()
	return m
}

// Update edits the text with a key or a paste, or moves the cursor. Moves between lines follow the lines of
// the last Resize.
func (m *Model) Update(msg tea.Msg) {
	m.notice = ""
	key, ok := msg.(tea.KeyPressMsg)
	if ok {
		switch key.String() {
		case "up", "ctrl+p":
			m.move(-1)
			return
		case "down", "ctrl+n":
			m.move(1)
			return
		case "pgup":
			m.move(-m.window.Height())
			return
		case "pgdown":
			m.move(m.window.Height())
			return
		}
	}
	m.goal = -1
	switch {
	case ok && (key.String() == "enter" || key.String() == "ctrl+m"):
		m.text.Insert("\n")
	case ok && (key.String() == "ctrl+home" || key.String() == "alt+<"):
		m.text.Go(0)
	case ok && (key.String() == "ctrl+end" || key.String() == "alt+>"):
		m.text.Go(len(m.Text()))
	default:
		if paste, ok := msg.(tea.PasteMsg); ok {
			msg = tea.PasteMsg{Content: spaces(paste.Content)}
		}
		m.text.Update(msg)
	}
	m.wrap()
}

// Notify shows a notice below the text until the next edit.
func (m *Model) Notify(notice string) { m.notice = notice }

// Text returns the text.
func (m *Model) Text() string { return m.text.String() }

// Saved takes the text as the one that Changed compares with.
func (m *Model) Saved() { m.start = m.Text() }

// Changed reports whether the text differs from the one that New got or that was saved last.
func (m *Model) Changed() bool { return m.Text() != m.start }

// Resize fits the box into width cells and at most height rows.
func (m *Model) Resize(meter cells.Meter, width, height int) {
	m.meter, m.width, m.shown = meter, width, nil
	if m.notice != "" {
		m.shown = meter.Wrap(m.notice, width-2)
	}
	m.wrap()
	room := max(1, height-frame-len(m.shown))
	line, _ := m.place()
	m.window.Follow(line, min(max(minText, len(m.lines)), room), len(m.lines))
}

// room returns the cells for text. Beside the edge of the box one more stays free, for the cursor at the end
// of a full line.
func (m *Model) room() int { return max(1, m.width-3) }

func (m *Model) wrap() {
	m.lines = m.meter.Break(m.Text(), m.room())
	if last := m.lines[len(m.lines)-1]; m.cell(last, last.To) > m.room() {
		m.lines = append(m.lines, cells.Span{From: last.To, To: last.To})
	}
}

// cell returns the cell of a line at which a byte of it is drawn.
func (m *Model) cell(line cells.Span, at int) int {
	return m.meter.Width(m.meter.Piece(m.Text(), cells.Span{From: line.From, To: at}))
}

// place returns the line and the cell of the cursor. Where a line is broken, that is the start of the next.
func (m *Model) place() (line, cell int) {
	at := m.text.At()
	for line+1 < len(m.lines) && m.lines[line+1].From <= at {
		line++
	}
	return line, m.cell(m.lines[line], at)
}

func (m *Model) move(lines int) {
	line, cell := m.place()
	if m.goal < 0 {
		m.goal = cell
	}
	to := rows.Clamp(line+lines, len(m.lines))
	target := m.lines[to]
	broken := to+1 < len(m.lines) && m.lines[to+1].From == target.To
	at, x := target.From, 0
	for at < target.To {
		next := at + len(cells.Character(m.Text()[at:target.To]))
		x += m.cell(cells.Span{From: at}, next)
		if x > m.goal || broken && next == target.To {
			break
		}
		at = next
	}
	m.text.Go(at)
}

// Rows returns the height of the box.
func (m *Model) Rows() int { return m.window.Height() + len(m.shown) + frame }

// Cursor returns the cell of the box where the next character goes.
func (m *Model) Cursor() (x, y int) {
	line, cell := m.place()
	top, _ := m.window.Rows()
	return min(cell+2, max(0, m.width-1)), line - top + 1
}

// View draws the box in the size of the last Resize. The cursor says whether the box has the focus.
func (m *Model) View(t theme.Theme, cursor theme.Cursor) string {
	edge := t.Quiet
	if cursor == theme.CursorActive {
		edge = t.Focus
	}
	line := func(text string) string {
		return edge.Render(t.Meter.Fit("│ ", min(2, m.width))) + t.Text.Render(t.Meter.Fit(text, m.width-2))
	}
	title := "╭ " + m.title + " "
	out := []string{edge.Render(t.Meter.Fit(title+strings.Repeat("─", max(0, m.width-t.Meter.Width(title))), m.width))}
	from, to := m.window.Rows()
	for i := from; i < from+m.window.Height(); i++ {
		text := ""
		if i < to {
			text = strings.TrimRight(m.meter.Piece(m.Text(), m.lines[i]), " ")
		}
		out = append(out, line(text))
	}
	for _, text := range m.shown {
		out = append(out, line(text))
	}
	return strings.Join(append(out, edge.Render("╰"+strings.Repeat("─", max(0, m.width-1)))), "\n")
}
