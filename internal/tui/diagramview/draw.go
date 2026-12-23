package diagramview

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// The sides of a cell that a line reaches.
const (
	left = 1 << iota
	right
	up
	down
)

var joints = [...]string{
	left | right: "─", up | down: "│", left | down: "┐", left | up: "┘", right | down: "┌", right | up: "└",
	left | right | down: "┬", left | right | up: "┴", up | down | left: "┤", up | down | right: "├", left | right | up | down: "┼",
}

// mark is a cell of a gap.
type mark struct {
	change      string
	sides       int
	lines       int
	turned      bool
	arrow, tail bool
}

func (m *mark) add(sides int, change string) {
	switch {
	case m.lines == 0:
		m.change = change
	case m.change != change:
		m.change = ""
	}
	m.sides |= sides
	m.lines++
}

func (m *mark) String() string {
	return joint(m.sides, m.change)
}

func joint(sides int, change string) string {
	if change == removed {
		switch sides {
		case left | right:
			return "┄"
		case up | down:
			return "┆"
		}
	}
	return joints[sides]
}

// draw returns the cells from..to of a row of the chart, and the cell at which they start, which is from or
// before it.
func (c *chart) draw(t theme.Theme, y, from, to, selected int) (runs []cells.Run, start int) {
	start = -1
	for i, l := range c.layers {
		if l.x+l.width+l.gap <= from || l.x >= to {
			continue
		}
		if start < 0 {
			start = l.x
		}
		runs = append(runs, c.drawLayer(t, i, y, selected)...)
		runs = append(runs, c.drawGap(t, l, y)...)
	}
	return runs, max(start, 0)
}

func (c *chart) drawLayer(t theme.Theme, at, y, selected int) []cells.Run {
	l := c.layers[at]
	for _, i := range l.items {
		it := c.items[i]
		if y < it.y || y >= it.y+it.height {
			continue
		}
		style := signStyle(t, sign(it.change))
		line := joint(left|right, it.change)
		if it.node < 0 {
			lead := strings.Repeat(line, min(1, len(it.text)))
			return []cells.Run{{Text: lead + it.text + strings.Repeat(line, l.width-len(lead)/len(line)-t.Meter.Width(it.text)), Style: style}}
		}
		text := it.border(y - it.y)
		if it.node == selected {
			style = t.Row(theme.CursorActive, style)
			text = heavy.Replace(text[:len("│")]) + text[len("│"):len(text)-len("│")] + heavy.Replace(text[len(text)-len("│"):])
			if y == it.y || y == it.y+it.height-1 {
				text = heavy.Replace(text)
			}
		}
		out := []cells.Run{{Text: text, Style: style}}
		port := y - it.y - 1
		if port < 0 || port > portBack || !it.right[port] {
			return append(out, cells.Run{Text: strings.Repeat(" ", l.width-it.width), Style: t.Text})
		}
		return append(out, c.lead(t, i, port, l))
	}
	return []cells.Run{{Text: strings.Repeat(" ", l.width), Style: t.Text}}
}

// lead draws the line from a box's port to the end of its layer.
func (c *chart) lead(t theme.Theme, from, port int, l layer) cells.Run {
	var m mark
	for _, k := range l.links {
		if k.from == from && k.port == port {
			m.add(left|right, k.change)
		}
	}
	text := strings.Repeat(m.String(), l.width-c.items[from].width)
	if port == portBack && text != "" {
		text = "◄" + strings.TrimPrefix(text, m.String())
	}
	return cells.Run{Text: text, Style: signStyle(t, sign(m.change))}
}

// border returns a row of a box.
func (it item) border(row int) string {
	inside := it.width - 2
	switch row {
	case 0:
		return "┌" + strings.Repeat("─", inside) + "┐"
	case it.height - 1:
		return "└" + strings.Repeat("─", inside) + "┘"
	case 1:
		return "│ " + it.text + " │"
	}
	return "│" + strings.Repeat(" ", inside) + "│"
}

var heavy = strings.NewReplacer("┌", "┏", "┐", "┓", "└", "┗", "┘", "┛", "─", "━", "│", "┃")

// drawGap draws the links between a layer and the next. Lines that only cross do not join: the vertical one
// passes over the other.
func (c *chart) drawGap(t theme.Theme, l layer, y int) []cells.Run {
	marks, over := make([]mark, l.gap), make([]mark, l.gap)
	across := func(from, to int, change string) {
		for x := from; x < to; x++ {
			marks[x].add(left|right, change)
		}
	}
	for _, k := range l.links {
		start, end := c.rows(k)
		away, back := down, up
		if end < start {
			away, back = up, down
		}
		switch {
		case start == end && y == start:
			across(0, l.gap, k.change)
		case y == start:
			across(0, k.column, k.change)
			marks[k.column].add(left|away, k.change)
			marks[k.column].turned = true
		case y == end:
			marks[k.column].add(back|right, k.change)
			marks[k.column].turned = true
			across(k.column+1, l.gap, k.change)
		case min(start, end) < y && y < max(start, end):
			over[k.column].add(up|down, k.change)
		}
		if y == start && k.back && c.items[k.from].node >= 0 && c.items[k.from].width == l.width {
			marks[0].arrow = true
		}
		if y == end && !k.back && c.items[k.to].node >= 0 {
			marks[l.gap-1].tail = true
		}
	}
	var out []cells.Run
	shown := ""
	for x := range marks {
		m := marks[x]
		if over[x].lines > 0 {
			if m.turned {
				m.add(over[x].sides, over[x].change)
			} else {
				m = over[x]
			}
		}
		text := " "
		switch {
		case m.arrow:
			text = "◄"
		case m.tail:
			text = "►"
		case m.lines > 0:
			text = m.String()
		}
		if n := len(out); n > 0 && (m.lines == 0 || m.change == shown) {
			out[n-1].Text += text
			continue
		}
		shown = m.change
		out = append(out, cells.Run{Text: text, Style: signStyle(t, sign(shown))})
	}
	return out
}

func marked(change, label string) string { return strings.TrimSpace(sign(change) + " " + label) }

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
