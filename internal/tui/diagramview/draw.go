package diagramview

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

var heavy = strings.NewReplacer("┌", "┏", "┐", "┓", "└", "┗", "┘", "┛", "─", "━", "│", "┃", "┬", "┯", "┴", "┷", "├", "┠", "┤", "┨")

// row returns the pieces of a row that reach into the cells from..to, and the cell where they start. The box of the
// selected node has a heavy border.
func (c *Chart) row(t theme.Theme, y, from, to, selected int) (runs []cells.Run, start int) {
	pieces := c.rows[y]
	first := max(0, sort.Search(len(pieces), func(i int) bool { return pieces[i].x > from })-1)
	for _, p := range pieces[first:] {
		if p.x >= to {
			break
		}
		style, text := signStyle(t, sign(p.part.change)), p.text
		if p.part.node != outside && p.part.node == selected {
			style = t.Row(theme.CursorActive, style)
			if p.part.border {
				text = heavy.Replace(text)
			}
		}
		runs = append(runs, cells.Run{Text: text, Style: style})
	}
	if len(pieces) > 0 {
		start = pieces[first].x
	}
	return runs, start
}

// Mark returns the sign of a change in its colour, in two cells.
func Mark(t theme.Theme, change string) string {
	return signStyle(t, sign(change)).Render(t.Meter.Fit(sign(change), 2))
}

func signStyle(t theme.Theme, sign string) lipgloss.Style {
	switch sign {
	case "+":
		return t.Plus
	case "-":
		return t.Minus
	case "~":
		return t.Changed
	}
	return t.Text
}

// FileCount is a number of files in words.
func FileCount(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}
