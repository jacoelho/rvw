// Package diagramview is a diagram in the terminal UI: the list of its nodes, which holds the
// selection, and beside it the drawing, which scrolls. It knows no keys and asks for nothing.
package diagramview

import (
	"strings"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// The changes that parts of a diagram are marked with. The agent writes modified, and rvw's package graph changed.
const (
	added    = "added"
	removed  = "removed"
	modified = "modified"
	changed  = "changed"
)

// sign returns the mark of a change, and "" for none.
func sign(change string) string {
	switch change {
	case added:
		return "+"
	case removed:
		return "-"
	case modified, changed:
		return "~"
	}
	return ""
}

// Nodes is the list of a diagram's nodes. The zero value is empty.
type Nodes struct {
	list   []PathNode
	window rows.Window
	cursor int
	paths  bool
}

// PathNode is a node whose label is a path.
type PathNode struct {
	Lead string // stands before the label and is never cut
	reviewapi.Node
}

// Show replaces the nodes and moves the cursor to the first.
func (n *Nodes) Show(nodes []reviewapi.Node) {
	list := make([]PathNode, len(nodes))
	for i, node := range nodes {
		list[i].Node = node
	}
	*n = Nodes{list: list}
}

// ShowPaths is Show for nodes whose labels lose their start instead of their end when there is no room for all
// of them. Nodes keeps list, so the caller must not change it.
func (n *Nodes) ShowPaths(list []PathNode) { *n = Nodes{list: list, paths: true} }

// Node returns the node at the cursor, and the zero Node when there is none.
func (n *Nodes) Node() reviewapi.Node {
	if len(n.list) == 0 {
		return reviewapi.Node{}
	}
	return n.list[n.cursor].Node
}

// At returns the place of the cursor in the list.
func (n *Nodes) At() int { return n.cursor }

// Move moves the cursor by i nodes.
func (n *Nodes) Move(i int) { n.cursor = rows.Clamp(n.cursor+i, len(n.list)) }

// Page moves the cursor by i windows.
func (n *Nodes) Page(i int) { n.Move(i * max(1, n.window.Height()-1)) }

// Home moves the cursor to the first node.
func (n *Nodes) Home() { n.cursor = 0 }

// End moves the cursor to the last node.
func (n *Nodes) End() { n.Move(len(n.list)) }

// Resize sets the number of lines that View draws and keeps the cursor among them, unless Scroll moved the
// list away from it.
func (n *Nodes) Resize(height int) { n.window.Follow(n.cursor, height, len(n.list)) }

// Scroll moves the drawn part of the list by i nodes, until the cursor moves.
func (n *Nodes) Scroll(i int) { n.window.Scroll(i) }

// Click moves the cursor to the node on a line of the view. It returns true when the cursor was there already.
func (n *Nodes) Click(line int) bool {
	row, ok := n.window.At(line)
	if !ok || row == n.cursor {
		return ok
	}
	n.cursor = row
	return false
}

// View draws the list in width cells and the height of the last Resize, with its cursor drawn as cursor.
func (n *Nodes) View(t theme.Theme, width int, cursor theme.Cursor) string {
	lines := make([]string, 0, n.window.Height())
	for i, to := n.window.Rows(); i < to; i++ {
		mark := theme.CursorNone
		if i == n.cursor {
			mark = cursor
		}
		lines = append(lines, n.line(t, n.list[i], width, mark))
	}
	return strings.Join(rows.Fill(lines, width, n.window.Height()), "\n")
}

// minLabel is the narrowest label worth showing beside the number of files.
const minLabel = 12

// cutPath cuts a path at its start, between two of its names where it can.
func cutPath(m cells.Meter, path string, width int) string {
	cut := m.CutStart(path, width)
	if at := strings.IndexByte(cut, '/'); cut != path && at > 0 {
		return "…" + cut[at:]
	}
	return cut
}

func (n *Nodes) line(t theme.Theme, node PathNode, width int, cursor theme.Cursor) string {
	change, text := sign(node.Change), t.Row(cursor, t.Text)
	files := ""
	if len(node.Files) > 0 {
		files = " " + FileCount(len(node.Files))
	}
	room := width - 4 - t.Meter.Width(files)
	if room < minLabel {
		files, room = "", width-4
	}
	label := node.Label
	if n.paths {
		label = node.Lead + cutPath(t.Meter, label, room-t.Meter.Width(node.Lead))
	}
	return text.Render(cursor.Sign()+" ") + t.Row(cursor, signStyle(t, change)).Render(t.Meter.Fit(change, 2)) +
		text.Render(t.Meter.Fit(label, room)) + t.Row(cursor, t.Quiet).Render(files)
}

// Drawing is the picture of a diagram with the notes around it. Show comes before its other methods.
type Drawing struct { //nolint:govet // fieldalignment: grouped by what the fields are about; there is one
	diagram  reviewapi.Diagram
	selected int      // the place of the node described below the drawing
	beside   int      // the place of a node to show with it, or -1
	chart    *chart   // nil before the first Resize
	intro    []string // the note in lines
	about    []string // a rule and the description of the selected node, in lines
	x, y     int      // the first cell and line shown; the lines count from the intro
	width    int
	height   int // without the lines below the drawing
	meter    cells.Meter
	outer    int // the height of the last Resize
	measured bool
	follow   bool // the described node or the size is another one, so Resize shows the node's box
}

// Show draws another diagram, from its top left until Describe selects a node. Drawing keeps d, so the caller must not change it.
func (d *Drawing) Show(diagram reviewapi.Diagram) {
	*d = Drawing{diagram: diagram, selected: -1, beside: -1}
}

// Describe selects the node at a place in the diagram, whose note is shown below the drawing. When it was not
// selected before, the next Resize scrolls to its box.
func (d *Drawing) Describe(node int) {
	d.follow = d.follow || d.selected != node
	d.selected = node
}

// Beside makes Resize show a node's box as far as it fits on the screen with the box of the selected node, or no
// other box for -1.
func (d *Drawing) Beside(node int) { d.beside = node }

// Resize sets the cells and lines that View draws, and what measures them.
func (d *Drawing) Resize(meter cells.Meter, width, height int) {
	d.follow = d.follow || d.measured && (width != d.width || height != d.outer)
	d.outer = height
	if d.chart == nil || meter != d.meter {
		d.chart = newChart(d.diagram, meter)
	}
	if !d.measured || meter != d.meter || width != d.width {
		d.meter, d.width, d.measured = meter, width, true
		d.intro = d.wrapped(d.diagram.Note)
	}
	d.about = nil
	if most := height / 3; d.selected >= 0 && most > 1 {
		if node := d.diagram.Nodes[d.selected]; node.Note != "" {
			d.about = append([]string{strings.Repeat("─", max(0, width))}, d.wrapped(node.Label+": "+node.Note)...)
			d.about = d.about[:min(most, len(d.about))]
		}
	}
	d.height = max(0, height-1-len(d.about))
	if d.follow {
		d.reveal(d.beside)
		d.reveal(d.selected)
		d.follow = false
	}
	d.scroll(0, 0)
}

// reveal scrolls no further than it must to show a node, if there is one.
func (d *Drawing) reveal(node int) {
	if node < 0 {
		return
	}
	box := d.chart.items[node]
	x, y := d.chart.layers[box.layer].x, len(d.intro)+box.y
	d.x = into(d.x, d.width, x-1, x+box.width+1)
	d.y = into(d.y, d.height, y, y+box.height)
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

// wrapped breaks text into lines of the drawing, with an empty line after them.
func (d *Drawing) wrapped(text string) []string {
	if text == "" {
		return nil
	}
	var out []string
	for _, line := range d.meter.Wrap(text, d.width-2) {
		out = append(out, " "+line)
	}
	return append(out, "")
}

// scroll moves the window by cells and lines, but not past the ends of the drawing.
func (d *Drawing) scroll(right, down int) {
	d.x = max(0, min(d.x+right, d.chart.width-d.width))
	d.y = max(0, min(d.y+down, len(d.intro)+d.chart.height-d.height))
}

// Move scrolls down by n lines.
func (d *Drawing) Move(n int) { d.scroll(0, n) }

// Sideways scrolls right by n cells.
func (d *Drawing) Sideways(n int) { d.scroll(n, 0) }

// Page scrolls down by n windows.
func (d *Drawing) Page(n int) { d.scroll(0, n*max(1, d.height-1)) }

// Home scrolls to the top left.
func (d *Drawing) Home() { d.x, d.y = 0, 0 }

// End scrolls to the last line.
func (d *Drawing) End() { d.scroll(0, len(d.intro)+d.chart.height) }

// View draws the diagram in the size of the last Resize. Its last line has the key to the marks and says
// where the drawing goes on.
func (d *Drawing) View(t theme.Theme) string {
	lines := make([]string, 0, d.height+len(d.about)+1)
	for i := d.y; len(lines) < d.height; i++ {
		switch at := i - len(d.intro); {
		case at < 0:
			lines = append(lines, t.Quiet.Render(t.Meter.Fit(d.intro[i], d.width)))
		case at < d.chart.height:
			runs, start := d.chart.draw(t, at, d.x, d.x+d.width, d.selected)
			lines = append(lines, t.Meter.Line(runs, d.x-start, d.width, t.Text))
		default:
			lines = append(lines, strings.Repeat(" ", max(0, d.width)))
		}
	}
	for i, line := range d.about {
		style := t.Text
		if i == 0 {
			style = t.Quiet
		}
		lines = append(lines, style.Render(t.Meter.Fit(line, d.width)))
	}
	return strings.Join(append(lines, d.legend(t)), "\n")
}

func (d *Drawing) legend(t theme.Theme) string {
	used := make(map[string]bool)
	for _, n := range d.diagram.Nodes {
		used[n.Change] = true
	}
	for _, e := range d.diagram.Edges {
		used[e.Change] = true
	}
	var out strings.Builder
	room := d.width
	put := func(text string, plain bool) {
		if n := t.Meter.Width(text); n <= room {
			style := t.Quiet
			if !plain {
				style = signStyle(t, strings.TrimSpace(text))
			}
			out.WriteString(style.Render(text))
			room -= n
		}
	}
	for _, change := range []string{added, removed, modified, changed} {
		if used[change] {
			put(" "+sign(change), false)
			put(" "+change+" ", true)
		}
	}
	more := d.more()
	if n := t.Meter.Width(more); more != "" && n <= room {
		put(strings.Repeat(" ", room-n), true)
		put(more, true)
	}
	return out.String() + strings.Repeat(" ", max(0, room))
}

// more names the sides where the drawing goes on.
func (d *Drawing) more() string {
	var out strings.Builder
	for _, side := range []struct {
		name string
		more bool
	}{
		{"←", d.x > 0},
		{"→", d.x+d.width < d.chart.width},
		{"↑", d.y > 0},
		{"↓", d.y+d.height < len(d.intro)+d.chart.height},
	} {
		if side.more {
			out.WriteString(side.name + " ")
		}
	}
	if out.Len() == 0 {
		return ""
	}
	return "more " + out.String()
}
