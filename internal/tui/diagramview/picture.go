package diagramview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"

	tea "charm.land/bubbletea/v2"
	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/render/png"

	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// Surface is what a diagram is drawn on.
type Surface struct {
	Ink   theme.Ink // of pictures
	Meter cells.Meter
	Cell  image.Point // the pixels of a cell, zero in a terminal that gets no pictures
}

func (s Surface) pictures() bool { return s.Cell.X > 0 && s.Cell.Y > 0 }

const (
	// margin is the empty space that lines keeps around a drawing, on both sides together.
	margin = 40
	// textLine is about the height of a line of text in a drawing at scale 1.
	textLine = 18
	// maxPixels limits a picture to 128 MiB.
	maxPixels = 32 << 20
	// tileWidth and tileHeight are the cells of a tile. The Kitty protocol numbers at most 297 cells in a row.
	tileWidth, tileHeight = 64, 24
)

// picture is a chart as pixels, in whole cells.
type picture struct {
	pixels *image.RGBA
	tiles  []tile
	nodes  []image.Rectangle // the pixels of each node's box
	ring   color.RGBA        // around the selected node
	cell   image.Point
	scale  int
}

// tile is a part of a picture, in cells. The terminal gets only the tiles that show.
type tile struct {
	image image.Image
	cells image.Rectangle
}

// unpaintable reports whether err is about a diagram that cannot be a picture but can be text.
func unpaintable(err error) bool {
	var large *diagram.LimitError
	var glyph *png.GlyphError
	return errors.As(err, &large) || errors.As(err, &glyph)
}

func (p Plan) paint(ctx context.Context) (Chart, error) {
	cell, scale := p.on.Cell, max(1, (p.on.Cell.Y+textLine/2)/textLine)
	held := glyphs{meter: p.on.Meter}
	f := flow{
		chart: p.flowchart(held.label), finish: p.finish, shown: held.line,
		limit: max(1, p.width*cell.X/scale-margin),
	}
	ink := p.on.Ink
	drawn, err := png.Draw(ctx, diagram.Themed{Diagram: &f, Theme: diagram.Theme{
		Background: rgb(ink.Background), NodeFill: rgb(ink.Fill), NodeStroke: rgb(ink.Line),
		Line: rgb(ink.Line), Text: rgb(ink.Text), MutedText: rgb(ink.Muted),
	}}, png.Options{Scale: scale, MaxPixels: maxPixels})
	if err = undrawn(err); err != nil {
		return Chart{}, fmt.Errorf("draw the diagram: %w", err)
	}
	pic := &picture{nodes: make([]image.Rectangle, len(p.diagram.Nodes)), ring: ink.Accent, cell: cell, scale: scale}
	size := pic.cover(drawn.Image.Bounds()).Max
	pic.pixels = image.NewRGBA(pic.inPixels(image.Rectangle{Max: size}))
	draw.Draw(pic.pixels, pic.pixels.Rect, image.NewUniform(ink.Background), image.Point{}, draw.Src)
	draw.Draw(pic.pixels, drawn.Image.Bounds(), drawn.Image, image.Point{}, draw.Src)
	pic.tiles = pic.cut(size)

	c := Chart{picture: pic, boxes: make([]diagram.Rect, len(pic.nodes)), width: size.X, height: size.Y}
	for i := range pic.nodes {
		pic.nodes[i] = drawn.Nodes[nodeID(i)]
		box := pic.cover(pic.ringed(i))
		c.boxes[i] = diagram.Rect{X: box.Min.X, Y: box.Min.Y, Width: box.Dx(), Height: box.Dy()}
	}
	return c, nil
}

// finish gives the parts of a scene the colours of their changes.
func (p Plan) finish(scene diagram.Scene) {
	changes := p.changes()
	of := func(id string) diagram.Color {
		switch sign(changes[id]) {
		case sign(added):
			return rgb(p.on.Ink.Plus)
		case sign(removed):
			return rgb(p.on.Ink.Minus)
		case sign(modified):
			return rgb(p.on.Ink.Changed)
		}
		return diagram.Color{}
	}
	for i := range scene.Boxes {
		scene.Boxes[i].Style.Stroke = of(scene.Boxes[i].ID)
	}
	for i := range scene.Lines {
		scene.Lines[i].Style.Stroke = of(scene.Lines[i].ID)
	}
	for i := range scene.Texts {
		t := &scene.Texts[i]
		t.Style.Text = of(t.Owner)
		joinSign(t, sign(changes[t.Owner]))
	}
}

// joinSign puts a sign that has a line of its own on the line of the first word, for which the padding of a node
// has room.
func joinSign(t *diagram.Text, sign string) {
	if t.Role != diagram.LabelText || len(t.Lines) < 2 || sign == "" || t.Lines[0] != sign {
		return
	}
	line := t.Rect.Height / len(t.Lines)
	t.Rect.Y += line / 2
	t.Rect.Height -= line
	t.Lines = append([]string{sign + " " + t.Lines[1]}, t.Lines[2:]...)
}

func rgb(c color.RGBA) diagram.Color { return diagram.RGB(c.R, c.G, c.B) }

// cover returns the cells that some pixels are in.
func (p *picture) cover(r image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X/p.cell.X, r.Min.Y/p.cell.Y, (r.Max.X+p.cell.X-1)/p.cell.X, (r.Max.Y+p.cell.Y-1)/p.cell.Y)
}

func (p *picture) inPixels(r image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X*p.cell.X, r.Min.Y*p.cell.Y, r.Max.X*p.cell.X, r.Max.Y*p.cell.Y)
}

func (p *picture) cut(size image.Point) []tile {
	var tiles []tile
	for y := 0; y < size.Y; y += tileHeight {
		for x := 0; x < size.X; x += tileWidth {
			at := image.Rect(x, y, min(x+tileWidth, size.X), min(y+tileHeight, size.Y))
			tiles = append(tiles, tile{image: p.pixels.SubImage(p.inPixels(at)), cells: at})
		}
	}
	return tiles
}

// ringed returns the pixels of a node with the ring that it has when it is selected.
func (p *picture) ringed(node int) image.Rectangle {
	return p.nodes[node].Inset(-4 * p.scale).Intersect(p.pixels.Rect)
}

// selected returns the part of the picture around a node, with a ring around the border of the node.
func (p *picture) selected(node int) tile {
	outer := p.ringed(node)
	at := p.cover(outer)
	part := image.NewRGBA(p.inPixels(at))
	draw.Draw(part, part.Rect, p.pixels, part.Rect.Min, draw.Src)
	inner := p.nodes[node].Inset(-p.scale)
	draw.Draw(part, outer, image.NewUniform(p.ring), image.Point{}, draw.Src)
	draw.Draw(part, inner, p.pixels, inner.Min, draw.Src)
	return tile{image: part, cells: at}
}

// Images returns the pictures of the drawing in the size of the last Resize, whose View starts at a cell of the
// screen. View leaves their place empty.
func (d *Drawing) Images(at image.Point) []tea.Image {
	if d.before != nil {
		return d.before.Images(at)
	}
	if d.chart == nil || d.chart.picture == nil {
		return nil
	}
	origin := at.Add(image.Pt(-d.x, len(d.intro)-d.y))
	clip := image.Rectangle{Min: at, Max: at.Add(image.Pt(d.width, d.height))}
	clip.Min.Y = max(clip.Min.Y, origin.Y)
	var images []tea.Image
	put := func(t tile) {
		if on := t.cells.Add(origin); on.Overlaps(clip) {
			images = append(images, tea.Image{
				Image: t.image, X: on.Min.X, Y: on.Min.Y, Width: on.Dx(), Height: on.Dy(), Clip: &clip,
				Fit: tea.FitStretch,
			})
		}
	}
	for _, t := range d.chart.picture.tiles {
		put(t)
	}
	if d.ring != nil {
		put(*d.ring)
	}
	return images
}
