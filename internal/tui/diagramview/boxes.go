package diagramview

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// box is where a node stands in the picture: its corners, in cells and lines, and its text without spaces.
type box struct {
	text           string
	change         string
	x0, y0, x1, y1 int
}

func boxText(n reviewapi.Node) string {
	return strings.ReplaceAll((cells.Meter{}).Label(marked(n.Change, n.Label)), " ", "")
}

// boxesOf finds the nodes in a picture. Nodes with the same mark and label are alike in it.
func boxesOf(picture []string, nodes []reviewapi.Node) []box {
	changes := make(map[string]string, len(nodes))
	for _, n := range nodes {
		changes[boxText(n)] = n.Change
	}
	grid := make([][]rune, len(picture))
	for y, line := range picture {
		for _, r := range line {
			grid[y] = append(grid[y], r)
			if (cells.Meter{}).Width(string(r)) == 2 {
				grid[y] = append(grid[y], 0)
			}
		}
	}
	var out []box
	for y, line := range grid {
		for x, r := range line {
			if r != '┌' {
				continue
			}
			b, ok := boxAt(grid, x, y)
			if !ok {
				continue
			}
			if b.change, ok = changes[b.text]; ok {
				out = append(out, b)
			}
		}
	}
	return out
}

// boxAt follows the border of the box whose top left corner is at x, y.
func boxAt(grid [][]rune, x, y int) (box, bool) {
	at := func(x, y int) rune {
		if y < len(grid) && x < len(grid[y]) {
			return grid[y][x]
		}
		return ' '
	}
	b := box{x0: x, y0: y, x1: x + 1, y1: y + 1}
	for at(b.x1, y) == '─' {
		b.x1++
	}
	for at(x, b.y1) == '│' {
		b.y1++
	}
	if at(b.x1, y) != '┐' || at(x, b.y1) != '└' || at(b.x1, b.y1) != '┘' {
		return box{}, false
	}
	var text strings.Builder
	for row := y + 1; row < b.y1; row++ {
		for column := x + 1; column < b.x1; column++ {
			if r := at(column, row); r != 0 && r != ' ' {
				text.WriteRune(r)
			}
		}
	}
	b.text = text.String()
	return b, true
}

var heavy = strings.NewReplacer("┌", "┏", "┐", "┓", "└", "┗", "┘", "┛", "─", "━", "│", "┃")

// runs draws line y of the picture: each box in the style of its change, and the selected one with a heavy border.
func (d *Drawing) runs(t theme.Theme, y int) []cells.Run {
	var on []box
	for _, b := range d.boxes {
		if b.y0 <= y && y <= b.y1 {
			on = append(on, b)
		}
	}
	slices.SortFunc(on, func(a, b box) int { return a.x0 - b.x0 })
	rest, at := d.picture[y], 0
	var out []cells.Run
	take := func(to int, style lipgloss.Style) {
		n := len(rest)
		for i, r := range rest {
			if at >= to {
				n = i
				break
			}
			at += (cells.Meter{}).Width(string(r))
		}
		out = append(out, cells.Run{Text: rest[:n], Style: style})
		rest = rest[n:]
	}
	for _, b := range on {
		take(b.x0, t.Text)
		style := signStyle(t, sign(b.change))
		if b.text != d.selected {
			take(b.x1+1, style)
			continue
		}
		style = t.Row(theme.CursorActive, style)
		for i, to := range []int{b.x0 + 1, b.x1, b.x1 + 1} {
			take(to, style)
			if i != 1 || y == b.y0 || y == b.y1 {
				out[len(out)-1].Text = heavy.Replace(out[len(out)-1].Text)
			}
		}
	}
	take(d.widest+1, t.Text)
	return out
}

// reveal scrolls no further than it must to show the selected node.
func (d *Drawing) reveal() {
	i := slices.IndexFunc(d.boxes, func(b box) bool { return b.text == d.selected })
	if i < 0 {
		return
	}
	b := d.boxes[i]
	d.x = into(d.x, d.width, b.x0-1, b.x1+2)
	d.y = into(d.y, d.height, len(d.intro)+b.y0, len(d.intro)+b.y1+1)
}

// into returns the start of a window of some size that shows from..to, or its start when that is larger.
func into(at, size, from, to int) int {
	switch {
	case from < at, to-from > size:
		return from
	case to > at+size:
		return to - size
	}
	return at
}
