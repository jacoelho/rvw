// Package lineedit is a one-line text field of the terminal UI. It knows no keys but those that edit text.
package lineedit

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/textedit"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// maxBytes bounds a paste.
const maxBytes = 1 << 12

// Model is the field.
type Model struct{ text *textedit.Text }

// New returns an empty field.
func New() *Model { return &Model{textedit.New("", maxBytes)} }

// Update edits the text with a key or a paste, whose line ends become spaces. It reports whether the text is
// another one now.
func (m *Model) Update(msg tea.Msg) bool {
	if paste, ok := msg.(tea.PasteMsg); ok {
		msg = tea.PasteMsg{Content: strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(paste.Content)}
	}
	was := m.Text()
	m.text.Update(msg)
	return m.Text() != was
}

// Text returns the text.
func (m *Model) Text() string { return m.text.String() }

// window returns the part of the text that is drawn, and the cell of the cursor in it. The cursor may be in
// the cell after the text.
func (m *Model) window(meter cells.Meter, width int) (text string, cursor int) {
	from, at := 0, m.text.At()
	cursor = meter.Width(m.Text()[:at])
	for from < at && cursor >= width {
		first := cells.Character(m.Text()[from:])
		from += len(first)
		cursor -= meter.Width(first)
	}
	return m.Text()[from:], cursor
}

// Cursor returns the cell where the next character goes, in a field of width cells.
func (m *Model) Cursor(meter cells.Meter, width int) int {
	_, at := m.window(meter, width)
	return at
}

// View draws the field in width cells, or hint while it is empty.
func (m *Model) View(t theme.Theme, width int, hint string) string {
	if m.Text() == "" {
		return t.Quiet.Render(t.Meter.Fit(hint, width))
	}
	text, _ := m.window(t.Meter, width)
	return t.Text.Render(t.Meter.Fit(text, width))
}
