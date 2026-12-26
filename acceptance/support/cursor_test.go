//go:build darwin

package support_test

import (
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

func TestCursorRowFindsTheCursorOfTheFocus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, text string
		rows       []string
		y          int
	}{
		{name: "list", rows: []string{"   M a.txt │  1 one", "▸  M b.txt │  2 two"}, y: 1, text: "  M b.txt "},
		{name: "diff beside a folded group", rows: []string{" ▸ vendored │  1 one", "·  M b.txt │▸ 2 two"}, y: 1, text: " 2 two"},
		{name: "box over a diagram", rows: []string{"·  Three │  │   b.txt │", "         │  │ ▸ c.txt │"}, y: 1, text: " c.txt "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			y, text, found := screen(tc.rows).CursorRow()
			if y != tc.y || text != tc.text || !found {
				t.Errorf("CursorRow() = %d, %q, %t; want %d, %q, true", y, text, found, tc.y, tc.text)
			}
		})
	}
}

func TestCursorRowWithoutCursor(t *testing.T) {
	t.Parallel()
	if y, text, found := screen([]string{" ▸ vendored │  1 one"}).CursorRow(); found {
		t.Errorf("CursorRow() = %d, %q, true for a folded group, want no cursor", y, text)
	}
}

func screen(rows []string) support.Screen {
	var s support.Screen
	for _, row := range rows {
		var cells []support.Cell
		for _, r := range row {
			cells = append(cells, support.Cell{Text: string(r)})
		}
		s.Cells = append(s.Cells, cells)
	}
	return s
}
