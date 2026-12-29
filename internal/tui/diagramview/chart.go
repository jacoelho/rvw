package diagramview

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/terminal"

	"github.com/jacoelho/rvw/internal/reviewapi"
)

// Plan is a diagram and the space to lay it out for.
type Plan struct {
	diagram reviewapi.Diagram
	on      Surface
	width   int
}

// Chart is a diagram laid out from left to right.
type Chart struct {
	rows    [][]piece      // nil when there is a picture
	picture *picture       // nil when the chart is text
	boxes   []diagram.Rect // by node
	width   int
	height  int
}

// piece is a stretch of a row that belongs to one part of the diagram.
type piece struct {
	text string
	part part
	x    int
}

// part is what a cell shows: a node's box, or with outside a line, its label or nothing.
type part struct {
	change string
	node   int
	border bool
}

const outside = -1

// longest is the number of cells after which a piece ends, so that a frame of a wide chart measures only a little
// more than it shows.
const longest = 64

// Arrange lays a diagram out from left to right, within the width of the plan when it finds such a drawing.
// It takes seconds for the largest diagrams and ends early when ctx does. The chart is text on a surface that shows
// no pictures, and also when the picture passes a limit of lines or no font has a character of a label.
func Arrange(ctx context.Context, p Plan) (Chart, error) {
	if p.on.pictures() {
		chart, err := p.paint(ctx)
		if !unpaintable(err) {
			return chart, err
		}
	}
	return p.write(ctx)
}

func (p Plan) write(ctx context.Context) (Chart, error) {
	held := glyphs{meter: p.on.Meter}
	f := flow{chart: p.flowchart(held.label), finish: spaced, gap: 2}
	drawn, err := terminal.Render(ctx, &f, terminal.Options{Width: p.width, TextWidth: held.width})
	if err = undrawn(err); err != nil {
		return Chart{}, fmt.Errorf("lay out the diagram: %w", err)
	}
	return p.chart(drawn, f.scene, held), nil
}

// undrawn returns the error of a diagram that lines did not draw. A diagram that is hard to read in places has a
// complete drawing beside its error.
func undrawn(err error) error {
	if _, drawn := errors.AsType[*diagram.DefectsError](err); drawn {
		return nil
	}
	return err
}

func (p Plan) flowchart(label func(string) string) flowchart.Diagram {
	out := flowchart.Diagram{Direction: diagram.Right}
	for i, n := range p.diagram.Nodes {
		out.Nodes = append(out.Nodes, flowchart.Node{ID: nodeID(i), Label: label(marked(n.Change, n.Label))})
	}
	for i, e := range p.diagram.Edges {
		line := flowchart.Solid
		if e.Change == removed {
			line = flowchart.Dotted
		}
		out.Edges = append(out.Edges, flowchart.Edge{
			ID: edgeID(i), From: nodeID(e.From), To: nodeID(e.To), Label: label(marked(e.Change, e.Label)), Line: line,
		})
	}
	return out
}

func nodeID(i int) string { return "n" + strconv.Itoa(i) }
func edgeID(i int) string { return "e" + strconv.Itoa(i) }

// changes returns the change of each node and edge by its ID in the flowchart.
func (p Plan) changes() map[string]string {
	out := make(map[string]string, len(p.diagram.Nodes)+len(p.diagram.Edges))
	for i, n := range p.diagram.Nodes {
		out[nodeID(i)] = n.Change
	}
	for i, e := range p.diagram.Edges {
		out[edgeID(i)] = e.Change
	}
	return out
}

// flow keeps the scene that a flowchart is drawn from, because the drawing does not say where its edges are.
type flow struct {
	chart  flowchart.Diagram
	finish func(diagram.Scene) // changes the scene before it is drawn
	shown  func(string) string // returns a line as it is measured and drawn, or nil for as it is
	scene  diagram.Scene
	gap    int // what finish adds to the width of an edge's label
	limit  int // the widest scene to look for, or 0 for that of the medium
}

// Arrange places the flowchart for a medium, wider than its limit when only a downward one fits.
func (f *flow) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	measure := m.Measure
	m.Measure = func(text string, role diagram.TextRole) diagram.Size {
		if f.shown != nil {
			text = f.shown(text)
		}
		size := measure(text, role)
		if role == diagram.EdgeText {
			size.Width += f.gap
		}
		return size
	}
	m.MaxWidth = cmp.Or(f.limit, m.MaxWidth)
	scene, err := f.chart.Arrange(ctx, m, o)
	if err == nil && turned(scene, f.chart.Edges) {
		m.MaxWidth = 0
		scene, err = f.chart.Arrange(ctx, m, o)
	}
	if err != nil {
		return diagram.Scene{}, fmt.Errorf("arrange the flowchart: %w", err)
	}
	f.finish(scene)
	if f.shown != nil {
		for _, t := range scene.Texts {
			for i, line := range t.Lines {
				t.Lines[i] = f.shown(line)
			}
		}
	}
	f.scene = scene
	return scene, nil
}

func spaced(scene diagram.Scene) {
	for _, t := range scene.Texts {
		if t.Role != diagram.EdgeText {
			continue
		}
		for i, line := range t.Lines {
			t.Lines[i] = " " + line + " "
		}
	}
}

// turned reports whether a scene runs downward, which lines tries when nothing else fits the width. From left
// to right, no edge joins two boxes that stand above each other.
func turned(scene diagram.Scene, edges []flowchart.Edge) bool {
	boxes := make(map[string]diagram.Rect, len(scene.Boxes))
	for _, b := range scene.Boxes {
		boxes[b.ID] = b.Rect
	}
	for _, e := range edges {
		from, to := boxes[e.From], boxes[e.To]
		if from.X < to.X+to.Width && to.X < from.X+from.Width {
			return true
		}
	}
	return false
}

// chart cuts the rows of a drawing where another part of the diagram starts.
func (p Plan) chart(drawn terminal.Drawing, scene diagram.Scene, held glyphs) Chart {
	c := Chart{
		width: scene.Size.Width, height: len(drawn.Lines),
		boxes: make([]diagram.Rect, len(p.diagram.Nodes)), rows: make([][]piece, len(drawn.Lines)),
	}
	for i := range c.boxes {
		c.boxes[i] = drawn.Nodes[nodeID(i)]
	}
	parts := p.parts(scene, c.boxes)
	for y, line := range drawn.Lines {
		x := 0
		for cluster := range p.on.Meter.Clusters(line) {
			at := parts[y][min(x, c.width-1)]
			if n := len(c.rows[y]); n > 0 && c.rows[y][n-1].part == at && x-c.rows[y][n-1].x < longest {
				c.rows[y][n-1].text += held.shown(cluster)
			} else {
				c.rows[y] = append(c.rows[y], piece{text: held.shown(cluster), part: at, x: x})
			}
			x += held.width(cluster)
		}
	}
	return c
}

// parts returns the part that each cell of a scene shows. A cell where lines with different changes cross has none
// of them.
func (p Plan) parts(scene diagram.Scene, boxes []diagram.Rect) [][]part {
	parts, used := make([][]part, scene.Size.Height), make([][]bool, scene.Size.Height)
	for y := range parts {
		parts[y], used[y] = make([]part, scene.Size.Width), make([]bool, scene.Size.Width)
		for x := range parts[y] {
			parts[y][x].node = outside
		}
	}
	changes := p.changes()
	for _, l := range scene.Lines {
		change := changes[l.ID]
		for i := range len(l.Points) - 1 {
			fill(between(l.Points[i], l.Points[i+1]), func(x, y int) {
				if !used[y][x] {
					parts[y][x].change, used[y][x] = change, true
				} else if parts[y][x].change != change {
					parts[y][x].change = ""
				}
			})
		}
	}
	for _, t := range scene.Texts {
		if change, ok := changes[t.Owner]; ok {
			fill(t.Rect, func(x, y int) { parts[y][x].change = change })
		}
	}
	for i, box := range boxes {
		fill(box, func(x, y int) {
			border := x == box.X || x == box.X+box.Width-1 || y == box.Y || y == box.Y+box.Height-1
			parts[y][x] = part{change: p.diagram.Nodes[i].Change, node: i, border: border}
		})
	}
	return parts
}

// between returns the cells of a straight line, with both its ends.
func between(a, b diagram.Point) diagram.Rect {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return diagram.Rect{X: x, Y: y, Width: max(a.X, b.X) - x + 1, Height: max(a.Y, b.Y) - y + 1}
}

func fill(r diagram.Rect, set func(x, y int)) {
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			set(x, y)
		}
	}
}

func marked(change, label string) string { return strings.TrimSpace(sign(change) + " " + label) }
