// Package composer is the editor for a comment's text in the terminal UI: a box with a title, the text and
// a notice. It knows no keys but those that edit text, and saves nothing.
package composer

import (
	"cmp"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

const (
	minText = 3
	// frame is the rows of the box around the text and the notice.
	frame = 2
	// maxBytes and maxLines are more than the server accepts in a comment, so they only bound a paste.
	maxBytes = 1 << 16
	maxLines = 10_000
)

const reduced = "The editor cannot hold all of this text, such as its control characters. If you change it, saving keeps only what is left here."

// Model is the editor.
type Model struct {
	title  string
	start  string
	notice string
	lost   string   // reduced when the editor left out text, else empty
	shown  []string // the notice, or else lost, in lines
	area   textarea.Model
	width  int
}

// New returns an editor with the cursor at the end of text. Tabs in text become spaces and line
// ends become newlines. What the editor cannot hold, such as control characters, is left out, which a notice says;
// Changed compares with the text that is left.
func New(title, text string) *Model {
	text = strings.NewReplacer("\t", strings.Repeat(" ", cells.TabWidth), "\r\n", "\n").Replace(text)
	area := textarea.New()
	area.Prompt, area.ShowLineNumbers, area.EndOfBufferCharacter = "", false, ' '
	area.CharLimit, area.MaxContentHeight = maxBytes, maxLines
	area.DynamicHeight, area.MinHeight = true, minText
	area.SetVirtualCursor(false)
	area.SetStyles(textarea.Styles{})
	keys := &area.KeyMap
	for _, b := range []*key.Binding{
		&keys.Paste, &keys.DeleteAfterCursor, // the terminal pastes, and ctrl+k is not the editor's
		&keys.SelectCharacterForward, &keys.SelectCharacterBackward, &keys.SelectWordForward, &keys.SelectWordBackward,
	} {
		b.SetEnabled(false)
	}
	area.Focus()
	area.SetValue(text)
	m := &Model{area: area, title: title, start: area.Value()}
	if m.start != text {
		m.lost = reduced
	}
	return m
}

// Update edits the text with a key or a paste.
func (m *Model) Update(msg tea.Msg) {
	m.area, _ = m.area.Update(msg)
	m.notice = ""
}

// Notify shows a notice below the text until the next edit.
func (m *Model) Notify(notice string) { m.notice = notice }

// Retitle replaces the title.
func (m *Model) Retitle(title string) { m.title = title }

// Text returns the text.
func (m *Model) Text() string { return m.area.Value() }

// Saved takes the text as the one that Changed compares with.
func (m *Model) Saved() { m.start, m.lost = m.Text(), "" }

// Changed reports whether the text differs from the one that New got or that was saved last.
func (m *Model) Changed() bool { return m.Text() != m.start }

// Resize fits the box into width cells and at most height rows.
func (m *Model) Resize(meter cells.Meter, width, height int) {
	m.width, m.shown = width, nil
	if notice := cmp.Or(m.notice, m.lost); notice != "" {
		m.shown = meter.Wrap(notice, width-2)
	}
	room := max(1, height-frame-len(m.shown))
	m.area.MinHeight, m.area.MaxHeight = min(minText, room), room
	// Below the edge of the box one cell stays free for the cursor at the end of a full line.
	m.area.SetWidth(max(1, width-3))
}

// Rows returns the height of the box.
func (m *Model) Rows() int { return m.area.Height() + len(m.shown) + frame }

// Cursor returns the cell of the box where the next character goes.
func (m *Model) Cursor() (x, y int) {
	at := m.area.Cursor()
	if at == nil {
		return 0, 0
	}
	return at.X + 2, at.Y + 1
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
	for text := range strings.SplitSeq(m.area.View(), "\n") {
		out = append(out, line(ansi.Strip(text)))
	}
	for _, text := range m.shown {
		out = append(out, line(text))
	}
	return strings.Join(append(out, edge.Render("╰"+strings.Repeat("─", max(0, m.width-1)))), "\n")
}
