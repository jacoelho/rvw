// Package rows scrolls a list of rows in a window of screen lines.
package rows

import "strings"

// Scroll returns the first shown row of a window of height rows over count rows, starting from top and
// moving only as far as needed to show cursor.
func Scroll(top, cursor, height, count int) int {
	if height <= 0 {
		return 0
	}
	top = min(top, cursor)
	top = max(top, cursor-height+1)
	return max(0, min(top, count-height))
}

// Clamp returns the row nearest to i among count rows, and 0 when there are none.
func Clamp(i, count int) int { return max(0, min(i, count-1)) }

// Fill adds blank lines of width cells until there are height lines.
func Fill(lines []string, width, height int) []string {
	for len(lines) < height {
		lines = append(lines, strings.Repeat(" ", max(0, width)))
	}
	return lines
}

// Window is the part of a list that is on the screen. It follows the cursor, and can be scrolled away from
// it until the cursor moves. The zero value has no lines.
type Window struct {
	top, height   int
	cursor, count int
}

// Follow sets the lines of the window, the cursor and the number of rows. It shows the cursor when one of
// them changes.
func (w *Window) Follow(cursor, height, count int) {
	if next := (Window{top: w.top, height: height, cursor: cursor, count: count}); next != *w {
		*w = next
		w.top = Scroll(w.top, cursor, height, count)
	}
}

// Scroll moves the window by n rows and leaves the cursor.
func (w *Window) Scroll(n int) { w.top = max(0, min(w.top+n, w.count-w.height)) }

// Height returns the lines of the window.
func (w *Window) Height() int { return w.height }

// Rows returns the first shown row and the row after the last.
func (w *Window) Rows() (from, to int) { return w.top, min(w.count, w.top+w.height) }

// AppendVisible appends the visible rows, drawing the cursor with mark and the rest with its zero value.
func (w *Window) AppendVisible[Mark any](out []string, cursor int, mark Mark, draw func(int, Mark) string) []string {
	for i, to := w.Rows(); i < to; i++ {
		var at Mark
		if i == cursor {
			at = mark
		}
		out = append(out, draw(i, at))
	}
	return out
}

// At returns the row on a line of the window, and false when there is none.
func (w *Window) At(line int) (int, bool) {
	return w.top + line, 0 <= line && line < w.height && w.top+line < w.count
}
