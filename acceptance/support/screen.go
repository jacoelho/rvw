//go:build darwin

package support

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
)

// Cell is one character position of a terminal.
type Cell struct {
	// Foreground and Background are the colours the program chose, nil for the terminal's own.
	Foreground color.Color
	Background color.Color
	// Text is the character, with its combining marks. It is empty in the second cell of a wide
	// character.
	Text      string
	Bold      bool
	Faint     bool
	Italic    bool
	Underline bool
	Reverse   bool
}

// Screen is what a terminal showed at one moment.
type Screen struct {
	// Cells holds the rows from the top, each with every column.
	Cells [][]Cell
	// Cursor is the column and row of the cursor, from 0.
	Cursor image.Point
	// CursorVisible is false while the program hides the cursor.
	CursorVisible bool
	// Alternate is true on the alternate screen, which full-screen programs use.
	Alternate bool
}

func snapshot(emulator *cvt.Emulator) Screen {
	position := emulator.CursorPosition()
	screen := Screen{
		Cells:         make([][]Cell, emulator.Height()),
		Cursor:        image.Pt(position.X, position.Y),
		CursorVisible: !emulator.CursorHidden(),
		Alternate:     emulator.IsAltScreen(),
	}
	for y := range screen.Cells {
		row := make([]Cell, emulator.Width())
		for x := range row {
			if cell := emulator.CellAt(x, y); cell != nil {
				row[x] = convert(cell)
			}
		}
		screen.Cells[y] = row
	}
	return screen
}

func convert(cell *uv.Cell) Cell {
	style := cell.Style
	return Cell{
		Text: cell.Content, Foreground: style.Fg, Background: style.Bg,
		Bold: style.Attrs&uv.AttrBold != 0, Faint: style.Attrs&uv.AttrFaint != 0,
		Italic: style.Attrs&uv.AttrItalic != 0, Reverse: style.Attrs&uv.AttrReverse != 0,
		Underline: style.Underline != uv.UnderlineNone,
	}
}

// Rows returns the text of each row without the spaces at its end.
func (s Screen) Rows() []string {
	rows := make([]string, len(s.Cells))
	for y, cells := range s.Cells {
		var text strings.Builder
		for _, cell := range cells {
			text.WriteString(cell.Text)
		}
		rows[y] = strings.TrimRight(text.String(), " ")
	}
	return rows
}

// String returns the rows as lines, without the empty rows at the bottom.
func (s Screen) String() string { return strings.TrimRight(strings.Join(s.Rows(), "\n"), "\n") }

// Contains reports whether one row holds text.
func (s Screen) Contains(text string) bool {
	_, found := s.Find(text)
	return found
}

// ShowsAll returns a condition for Terminal.WaitFor: the screen contains every text.
func ShowsAll(texts ...string) func(Screen) bool {
	return func(s Screen) bool {
		return !slices.ContainsFunc(texts, func(text string) bool { return !s.Contains(text) })
	}
}

// Find returns the column and row of the first cell of text, searching from the top left.
func (s Screen) Find(text string) (at image.Point, found bool) {
	for y, row := range s.Rows() {
		offset := strings.Index(row, text)
		if offset < 0 {
			continue
		}
		for x, cell := range s.Cells[y] {
			if offset <= 0 && cell.Text != "" {
				return image.Pt(x, y), true
			}
			offset -= len(cell.Text)
		}
	}
	return image.Point{}, false
}
