package tui

import (
	"fmt"

	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// listRows draws the rows of a window's list that fit in height lines, with the row at the cursor among them.
// The position says which rows they are, for the title. It is empty when all are shown.
func listRows(at, height, count int, text func(i int) string) (lines []string, position string) {
	top := rows.Scroll(0, at, height, count)
	end := min(count, top+height)
	for i := top; i < end; i++ {
		cursor := theme.CursorNone
		if i == at {
			cursor = theme.CursorActive
		}
		lines = append(lines, cursor.Sign()+" "+text(i))
	}
	if end-top < count {
		position = fmt.Sprintf(", %d to %d", top+1, end)
	}
	return lines, position
}
