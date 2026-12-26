//go:build darwin

package support

import (
	"fmt"
	"strings"
)

const (
	// CursorMark stands in the row of the cursor in the panel or box with the focus. A folded group of the
	// file list has the same mark.
	CursorMark = "▸"
	// PanelEdge stands between two panels and at the sides of a box.
	PanelEdge = "│"
)

// CursorRow returns the row of the cursor in the panel or box with the focus, and the text right of its mark up
// to the panel's edge. A panel has the mark at its left edge. A box has it after one space, and so does a folded
// group in the leftmost panel, which is not a cursor.
func (s Screen) CursorRow() (y int, text string, found bool) {
	for y, row := range s.Rows() {
		for i, part := range strings.Split(row, PanelEdge) {
			if i > 0 {
				part = strings.TrimPrefix(part, " ")
			}
			if text, found := strings.CutPrefix(part, CursorMark); found {
				return y, text, true
			}
		}
	}
	return 0, "", false
}

// CursorOn returns a condition for Terminal.WaitFor: the cursor is on a row that holds text.
func CursorOn(text string) func(Screen) bool {
	return func(s Screen) bool {
		_, row, found := s.CursorRow()
		return found && strings.Contains(row, text)
	}
}

// PressUntil sends key until the screen meets condition. After each press it waits until handled reports that
// the screen shows the effect of the key. A change elsewhere on the screen, such as line counts that arrive
// late, is not that effect.
func (term *Terminal) PressUntil(key, what string, handled func(before, after Screen) bool, condition func(Screen) bool) {
	term.t.Helper()
	const limit = 200
	for range limit {
		before := term.Screen()
		if condition(before) {
			return
		}
		term.Send(key)
		term.WaitFor(fmt.Sprintf("the effect of %q, on the way to %s", key, what), func(after Screen) bool { return handled(before, after) })
	}
	term.WaitFor(fmt.Sprintf("%s after pressing %q %d times", what, key, limit), condition)
}

// MoveCursorDown moves the cursor down until the screen meets condition. The panel must show the rows on the
// way without scrolling, and nothing may arrive above the cursor meanwhile, because that moves it down too.
func (term *Terminal) MoveCursorDown(what string, condition func(Screen) bool) {
	term.t.Helper()
	term.WaitFor("a cursor", CursorOn(""))
	term.PressUntil(KeyDown, what, cursorLower, condition)
}

// MoveCursorDownTo moves the cursor down to the row that holds text.
func (term *Terminal) MoveCursorDownTo(text string) {
	term.t.Helper()
	term.MoveCursorDown("the cursor at "+text, CursorOn(text))
}

func cursorLower(before, after Screen) bool {
	from, _, foundBefore := before.CursorRow()
	to, _, foundAfter := after.CursorRow()
	return foundBefore && foundAfter && to > from
}
