// Package lineedit is a one-line text field of the terminal UI. It knows no keys but those that edit text.
package lineedit

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// maxChars bounds a paste.
const maxChars = 1024

// Model is the field.
type Model struct{ input textinput.Model }

// New returns an empty field.
func New() *Model {
	in := textinput.New()
	in.CharLimit = maxChars
	in.SetVirtualCursor(false)
	keys := &in.KeyMap
	for _, b := range []*key.Binding{
		&keys.Paste, &keys.DeleteAfterCursor, // the terminal pastes, and ctrl+k is not the field's
		&keys.AcceptSuggestion, &keys.NextSuggestion, &keys.PrevSuggestion,
	} {
		b.SetEnabled(false)
	}
	in.Focus()
	return &Model{in}
}

// Update edits the text with a key or a paste. It reports whether the text is another one now.
func (m *Model) Update(msg tea.Msg) bool {
	was := m.input.Value()
	m.input, _ = m.input.Update(msg)
	return m.input.Value() != was
}

// Text returns the text.
func (m *Model) Text() string { return m.input.Value() }

// window returns the part of the text that is drawn, and the cell of the cursor in it. The cursor may be in
// the cell after the text.
func (m *Model) window(meter cells.Meter, width int) (text string, cursor int) {
	all := []rune(m.input.Value())
	at := min(m.input.Position(), len(all))
	from := 0
	for from < at && meter.Width(string(all[from:at])) >= width {
		from++
	}
	return string(all[from:]), meter.Width(string(all[from:at]))
}

// Cursor returns the cell where the next character goes, in a field of width cells.
func (m *Model) Cursor(meter cells.Meter, width int) int {
	_, at := m.window(meter, width)
	return at
}

// View draws the field in width cells, or hint while it is empty.
func (m *Model) View(t theme.Theme, width int, hint string) string {
	if m.input.Value() == "" {
		return t.Quiet.Render(t.Meter.Fit(hint, width))
	}
	text, _ := m.window(t.Meter, width)
	return t.Text.Render(t.Meter.Fit(text, width))
}
