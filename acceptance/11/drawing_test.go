//go:build darwin

package diagram_test

import (
	"image"
	"strings"

	"github.com/jacoelho/rvw/acceptance/support"
)

// findBoxed returns the rectangle of the box that holds label whole, with its border. A label that stands
// anywhere else, such as in the list of nodes, or in a box whose border is not complete, is not found.
func findBoxed(s support.Screen, label string) (box image.Rectangle, found bool) {
	for y := range s.Cells {
		for _, span := range spans(s, y, label) {
			if box, found = boxAround(s, span); found {
				return box, true
			}
		}
	}
	return image.Rectangle{}, false
}

// spans returns the cells of every text in row y, each as a rectangle of one row.
func spans(s support.Screen, y int, text string) []image.Rectangle {
	var row strings.Builder
	var columns []int
	for x, cell := range s.Cells[y] {
		for range len(cell.Text) {
			columns = append(columns, x)
		}
		row.WriteString(cell.Text)
	}
	columns = append(columns, len(s.Cells[y]))
	var found []image.Rectangle
	for from := 0; ; {
		offset := strings.Index(row.String()[from:], text)
		if offset < 0 {
			return found
		}
		start := from + offset
		from = start + len(text)
		found = append(found, image.Rect(columns[start], y, columns[from], y+1))
	}
}

// boxAround returns the box whose sides are the nearest line characters around the text at span.
func boxAround(s support.Screen, span image.Rectangle) (box image.Rectangle, found bool) {
	reach := func(at, step image.Point) image.Point {
		for at = at.Add(step); inside(s, at) && !isLine(s, at); {
			at = at.Add(step)
		}
		return at
	}
	last := image.Pt(span.Max.X-1, span.Min.Y)
	left, right := reach(span.Min, image.Pt(-1, 0)).X, reach(last, image.Pt(1, 0)).X
	top, bottom := reach(span.Min, image.Pt(0, -1)).Y, reach(span.Min, image.Pt(0, 1)).Y
	for corner, characters := range map[image.Point]string{
		{X: left, Y: top}: "┌╭┏╔", {X: right, Y: top}: "┐╮┓╗", {X: left, Y: bottom}: "└╰┗╚", {X: right, Y: bottom}: "┘╯┛╝",
	} {
		if !inside(s, corner) || !strings.Contains(characters, textAt(s, corner)) {
			return image.Rectangle{}, false
		}
	}
	for x := left; x <= right; x++ {
		if !isBorder(s, image.Pt(x, top)) || !isBorder(s, image.Pt(x, bottom)) {
			return image.Rectangle{}, false
		}
	}
	for y := top; y <= bottom; y++ {
		if !isBorder(s, image.Pt(left, y)) || !isBorder(s, image.Pt(right, y)) {
			return image.Rectangle{}, false
		}
	}
	return image.Rect(left, top, right+1, bottom+1), true
}

func inside(s support.Screen, at image.Point) bool {
	return at.Y >= 0 && at.Y < len(s.Cells) && at.X >= 0 && at.X < len(s.Cells[at.Y])
}

func textAt(s support.Screen, at image.Point) string {
	if text := s.Cells[at.Y][at.X].Text; text != "" {
		return text
	}
	return " "
}

// isLine reports a character of the block U+2500 to U+257F.
func isLine(s support.Screen, at image.Point) bool { return hasRune(textAt(s, at), '─', '╿') }

// isBorder also accepts an arrow or a triangle, which an edge can put on the border it ends at.
func isBorder(s support.Screen, at image.Point) bool {
	text := textAt(s, at)
	return isLine(s, at) || hasRune(text, '←', '⇿') || hasRune(text, '■', '◿')
}

func hasRune(text string, first, last rune) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return first <= r && r <= last })
}

// region returns the rows of area as text.
func region(s support.Screen, area image.Rectangle) string {
	var out strings.Builder
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			out.WriteString(s.Cells[y][x].Text)
		}
		out.WriteString("\n")
	}
	return out.String()
}
