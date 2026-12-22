package diagramview

import (
	"cmp"
	"math"
	"slices"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
)

// chart is a diagram laid out as a left-to-right flowchart: layers of items, and links that each join two
// neighbouring layers. An edge that spans several layers has an item in each one between, so no line
// crosses a box. An edge that closes a cycle is laid out in reverse, with its arrowhead at its start.
type chart struct {
	items  []item
	layers []layer
	width  int
	height int
}

// layer holds its items from top to bottom, and the links to the layer after it.
type layer struct {
	items []int
	links []link
	x     int
	width int
	gap   int // the cells between this layer and the next, among them two free ones for each arrowhead
}

// item is a node's box, or a piece of an edge: one row, with the edge's label on one of its pieces.
type item struct {
	text   string
	change string
	node   int // -1 for a piece of an edge
	layer  int
	place  int // among the items of its layer
	y      int
	height int
	width  int
	right  [2]bool // whether a line goes on from the port on the right side
	back   bool    // whether the edge of this piece is laid out in reverse
}

// The ports of a box, one row each. Edges that close a cycle have their own, so that their arrowheads do
// not stand among the lines that leave the box.
const (
	portForward = iota
	portBack
)

// link is a line from an item to one in the next layer.
type link struct {
	change         string
	from, to, port int
	entry          int // the row of the box on the right where the line ends
	column         int // of its vertical part, in the gap
	back           bool
}

// ends returns the rows of a link's left and right end, from the tops of its items.
func (c *chart) ends(k link) (start, end int) {
	if c.items[k.from].node >= 0 {
		start = 1 + k.port
	}
	if c.items[k.to].node >= 0 {
		end = 1 + k.entry
	}
	return start, end
}

// rows returns the rows of a link's left and right end.
func (c *chart) rows(k link) (start, end int) {
	start, end = c.ends(k)
	return c.items[k.from].y + start, c.items[k.to].y + end
}

const (
	boxHeight = 3
	boxFrame  = 4 // the cells of a box beside its label
	minGap    = 4
	sweeps    = 12
)

func newChart(d reviewapi.Diagram, meter cells.Meter) *chart {
	c := &chart{}
	for i, n := range d.Nodes {
		text := meter.Label(marked(n.Change, n.Label))
		c.items = append(c.items, item{text: text, change: n.Change, node: i, height: boxHeight, width: meter.Width(text) + boxFrame})
	}
	lines := arcs(d)
	c.addLayers(d, ranks(len(d.Nodes), lines), lines, meter)
	c.sortLayers()
	c.addEntries()
	c.placeRows()
	c.placeColumns()
	return c
}

// arc is an edge from its left node to its right one.
type arc struct {
	left, right int
	back        bool // whether the edge points left, because it closes a cycle
}

func arcs(d reviewapi.Diagram) []arc {
	back := backEdges(d)
	out := make([]arc, len(d.Edges))
	for i, e := range d.Edges {
		out[i] = arc{left: e.From, right: e.To}
		if back[i] {
			out[i] = arc{left: e.To, right: e.From, back: true}
		}
	}
	return out
}

// backEdges reports the edges that close a cycle. Without them the diagram has none.
func backEdges(d reviewapi.Diagram) []bool {
	out := make([][]int, len(d.Nodes))
	entered := make([]bool, len(d.Nodes))
	for i, e := range d.Edges {
		out[e.From] = append(out[e.From], i)
		entered[e.To] = true
	}
	const (
		open   = 1
		closed = 2
	)
	back, state := make([]bool, len(d.Edges)), make([]int, len(d.Nodes))
	var visit func(int)
	visit = func(node int) {
		state[node] = open
		for _, i := range out[node] {
			switch to := d.Edges[i].To; state[to] {
			case open:
				back[i] = true
			case closed:
			default:
				visit(to)
			}
		}
		state[node] = closed
	}
	for _, first := range []bool{true, false} {
		for node := range d.Nodes {
			if state[node] == 0 && entered[node] != first {
				visit(node)
			}
		}
	}
	return back
}

// ranks returns each node's distance from the left. A node with more edges to its right than to its left
// stands as far right as they allow, which keeps them short.
func ranks(nodes int, lines []arc) []int {
	rank := make([]int, nodes)
	for changed := true; changed; {
		changed = false
		for _, a := range lines {
			if rank[a.right] <= rank[a.left] {
				rank[a.right], changed = rank[a.left]+1, true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for node := range nodes {
			balance, room := 0, math.MaxInt
			for _, a := range lines {
				if a.left == node {
					balance++
					room = min(room, rank[a.right]-1)
				}
				if a.right == node {
					balance--
				}
			}
			if balance > 0 && room > rank[node] {
				rank[node], changed = room, true
			}
		}
	}
	return rank
}

// addLayers makes a layer of each rank, and one after it when an edge that starts there has a label.
func (c *chart) addLayers(d reviewapi.Diagram, rank []int, lines []arc, meter cells.Meter) {
	last := slices.Max(append([]int{0}, rank...))
	labelled := make([]bool, last+1)
	for i, e := range d.Edges {
		if marked(e.Change, e.Label) != "" {
			labelled[rank[lines[i].left]] = true
		}
	}
	at := make([]int, last+1)
	for r := range at {
		at[r] = len(c.layers)
		c.layers = append(c.layers, layer{})
		if labelled[r] {
			c.layers = append(c.layers, layer{})
		}
	}
	for node, r := range rank {
		c.addItem(node, at[r])
	}
	for i, e := range d.Edges {
		left, right, back := lines[i].left, lines[i].right, lines[i].back
		text := meter.Label(marked(e.Change, e.Label))
		port := portForward
		if back {
			port = portBack
			c.items[left].height = boxHeight + 1
		}
		c.items[left].right[port] = true
		from := left
		for l := at[rank[left]] + 1; l <= at[rank[right]]; l++ {
			to := right
			if l < at[rank[right]] {
				piece := item{change: e.Change, node: -1, height: 1, back: back}
				if text != "" {
					piece.text, piece.width = " "+text+" ", meter.Width(text)+boxFrame
					text = ""
				}
				to = len(c.items)
				c.items = append(c.items, piece)
				c.addItem(to, l)
			}
			c.layers[l-1].links = append(c.layers[l-1].links, link{from: from, to: to, port: port, change: e.Change, back: back})
			from = to
		}
	}
}

func (c *chart) addItem(i, at int) {
	l := &c.layers[at]
	c.items[i].layer, c.items[i].place = at, len(l.items)
	l.items = append(l.items, i)
	l.width = max(l.width, c.items[i].width)
}

// sortLayers orders the items of each layer so that few links cross: each goes to the mean place of the
// items it is linked with, in the layer before and the layer after in turn, and the best order is kept.
func (c *chart) sortLayers() {
	best, order := c.crossings(), c.order()
	for sweep := range sweeps {
		for i := 1; i < len(c.layers) && best > 0; i++ {
			at, side := i, i-1
			if sweep%2 == 1 {
				at = len(c.layers) - 1 - i
				side = at
			}
			c.sortLayer(at, c.layers[side].links)
		}
		if n := c.crossings(); n < best {
			best, order = n, c.order()
		}
	}
	for i := range c.layers {
		c.setOrder(i, order[i])
	}
}

func (c *chart) order() [][]int {
	out := make([][]int, len(c.layers))
	for i, l := range c.layers {
		out[i] = slices.Clone(l.items)
	}
	return out
}

func (c *chart) setOrder(at int, items []int) {
	c.layers[at].items = items
	for place, i := range items {
		c.items[i].place = place
	}
}

func (c *chart) sortLayer(at int, links []link) {
	type mean struct{ sum, n float64 }
	means := make(map[int]mean)
	for _, k := range links {
		here, there := k.from, k.to
		if c.items[here].layer != at {
			here, there = there, here
		}
		m := means[here]
		means[here] = mean{m.sum + float64(c.items[there].place), m.n + 1}
	}
	value := func(i int) float64 {
		if m := means[i]; m.n > 0 {
			return m.sum / m.n
		}
		return float64(c.items[i].place)
	}
	items := slices.Clone(c.layers[at].items)
	slices.SortStableFunc(items, func(a, b int) int { return cmp.Compare(value(a), value(b)) })
	c.setOrder(at, items)
}

func (c *chart) crossings() int {
	n := 0
	for _, l := range c.layers {
		for i, a := range l.links {
			for _, b := range l.links[:i] {
				from := c.items[a.from].place - c.items[b.from].place
				to := c.items[a.to].place - c.items[b.to].place
				if from*to < 0 {
					n++
				}
			}
		}
	}
	return n
}

// addEntries gives the links into a box their rows. Those that share no line at their start share one row; any
// other gets its own, because a line that both splits and merges seems to join nodes that have no edge.
func (c *chart) addEntries() {
	split := make([]bool, len(c.items)) // whether the line of a piece shares its start
	for _, l := range c.layers {
		type port struct{ item, port int }
		lines := make(map[port]int)
		for _, k := range l.links {
			lines[port{k.from, k.port}]++
		}
		order := make([]int, len(l.links))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int {
			ka, kb := l.links[a], l.links[b]
			return cmp.Or(c.items[ka.from].place-c.items[kb.from].place, ka.port-kb.port)
		})
		entries, shared := make(map[int]int), make(map[port]int)
		for _, i := range order {
			k := &l.links[i]
			alone := lines[port{k.from, k.port}] == 1 && !split[k.from]
			if c.items[k.to].node < 0 {
				split[k.to] = !alone
				continue
			}
			if entry, ok := shared[port{k.to, k.port}]; ok && alone {
				k.entry = entry
				continue
			}
			k.entry = entries[k.to]
			entries[k.to]++
			if alone {
				shared[port{k.to, k.port}] = k.entry
			}
			c.items[k.to].height = max(c.items[k.to].height, boxHeight+k.entry)
		}
	}
}

// space returns the free rows between two items of a layer, the upper first.
func (c *chart) space(above, below int) int {
	if c.items[above].node < 0 && c.items[below].node < 0 {
		return 0
	}
	return 1
}

// placeRows moves the items up and down until most links are straight.
func (c *chart) placeRows() {
	for i := range c.layers {
		c.alignLayer(i, nil)
	}
	for sweep := range sweeps {
		for i := 1; i < len(c.layers); i++ {
			if sweep%2 == 0 {
				at := len(c.layers) - 1 - i
				c.alignLayer(at, c.layers[at].links)
			} else {
				c.alignLayer(i, c.layers[i-1].links)
			}
		}
	}
	for i := range len(c.layers) - 1 {
		for {
			below, ok := c.setColumns(i)
			if ok {
				break
			}
			c.lower(below)
		}
	}
	top := math.MaxInt
	for _, it := range c.items {
		top = min(top, it.y)
	}
	for i := range c.items {
		c.items[i].y -= top
		c.height = max(c.height, c.items[i].y+c.items[i].height)
	}
}

// lower moves an item down by a row, and the ones below it as far as they must.
func (c *chart) lower(i int) {
	c.items[i].y++
	items := c.layers[c.items[i].layer].items
	for _, below := range items[c.items[i].place+1:] {
		above := items[c.items[below].place-1]
		c.items[below].y = max(c.items[below].y, c.items[above].y+c.items[above].height+c.space(above, below))
	}
}

// alignLayer gives each item the row nearest to the middle one of the items it is linked with that keeps
// the order and the space between items. Where two want the same rows, both move by their weight.
func (c *chart) alignLayer(at int, links []link) {
	wanted := make(map[int][]int)
	weight := make(map[int]float64)
	for _, k := range links {
		here, there := k.from, k.to
		start, end := c.ends(k)
		if c.items[here].layer != at {
			here, there, start, end = there, here, end, start
		}
		wanted[here] = append(wanted[here], c.items[there].y+end-start)
		weight[here]++
		if c.items[here].node < 0 && c.items[there].node < 0 {
			weight[here] = 8 // a bend in a long edge is worse than one at its end
		}
	}
	type block struct {
		mean, weight float64
		n            int
	}
	var blocks []block
	items := c.layers[at].items
	offsets := make([]int, len(items))
	for place, i := range items {
		if place > 0 {
			above := items[place-1]
			offsets[place] = offsets[place-1] + c.items[above].height + c.space(above, i)
		}
		b := block{mean: float64(c.items[i].y), weight: 0.1, n: 1}
		if rows := wanted[i]; len(rows) > 0 {
			slices.Sort(rows)
			b.mean, b.weight = float64(rows[(len(rows)-1)/2]+rows[len(rows)/2])/2, weight[i]
		}
		b.mean -= float64(offsets[place])
		for len(blocks) > 0 && blocks[len(blocks)-1].mean > b.mean {
			p := blocks[len(blocks)-1]
			blocks = blocks[:len(blocks)-1]
			both := p.weight + b.weight
			b = block{mean: (p.mean*p.weight + b.mean*b.weight) / both, weight: both, n: p.n + b.n}
		}
		blocks = append(blocks, b)
	}
	place := 0
	for _, b := range blocks {
		for range b.n {
			c.items[items[place]].y = int(math.Floor(b.mean+0.5)) + offsets[place]
			place++
		}
	}
}

// trunk is the vertical line in a gap that all links from one port share.
type trunk struct {
	links    []int
	row      int
	from, to int // the rows it spans
	column   int
}

// setColumns gives every trunk of a gap its column. Lines of different trunks never overlap and cross only at
// right angles. Where a line leaves on the row on which another arrives, the first must turn off before the
// other's trunks reach that row. When two such rules contradict each other it returns an item that has to
// move to another row.
func (c *chart) setColumns(at int) (blocked int, ok bool) {
	links := c.layers[at].links
	trunks := c.trunks(links)
	before := make([][]int, len(trunks)) // the trunks that must stand left of each
	shared := make([]int, len(trunks))   // the item whose row makes the last such rule of each
	for i, t := range trunks {
		for j, other := range trunks {
			if i == j {
				continue
			}
			for _, k := range other.links {
				if _, end := c.rows(links[k]); end == t.row {
					before[j] = append(before[j], i)
					shared[j] = links[k].to
				}
			}
		}
	}
	count := 1
	for range trunks {
		next := slices.IndexFunc(trunks, func(t trunk) bool { return t.column == 0 })
		for next < len(trunks) && (trunks[next].column > 0 || slices.ContainsFunc(before[next], func(i int) bool { return trunks[i].column == 0 })) {
			next++
		}
		if next == len(trunks) {
			i := slices.IndexFunc(trunks, func(t trunk) bool { return t.column == 0 })
			return shared[i], false
		}
		t := &trunks[next]
		column := 1
		for _, i := range before[next] {
			column = max(column, trunks[i].column+2)
		}
		for slices.ContainsFunc(trunks, func(o trunk) bool { return o.column == column && o.from <= t.to+1 && t.from <= o.to+1 }) {
			column += 2
		}
		t.column = column
		count = max(count, column)
		for _, k := range t.links {
			links[k].column = column
		}
	}
	c.layers[at].gap = max(minGap, count+3)
	return 0, true
}

// trunks returns the trunks of a gap, in the order in which they cross fewest others when placed from the
// left: those that go down from the lowest, then those that go up from the highest.
func (c *chart) trunks(links []link) []trunk {
	var out []trunk
	for i, k := range links {
		row, to := c.rows(k)
		t := slices.IndexFunc(out, func(t trunk) bool { return t.row == row })
		if t < 0 {
			t = len(out)
			out = append(out, trunk{row: row, from: row, to: row})
		}
		out[t].links = append(out[t].links, i)
		out[t].from, out[t].to = min(out[t].from, to), max(out[t].to, to)
	}
	out = slices.DeleteFunc(out, func(t trunk) bool { return t.from == t.to })
	slices.SortStableFunc(out, func(a, b trunk) int {
		downA, downB := a.to-a.row >= a.row-a.from, b.to-b.row >= b.row-b.from
		switch {
		case downA && downB:
			return b.row - a.row
		case downA:
			return -1
		case downB:
			return 1
		}
		return a.row - b.row
	})
	return out
}

func (c *chart) placeColumns() {
	for i := range c.layers {
		c.layers[i].x = c.width
		c.width += c.layers[i].width + c.layers[i].gap
	}
}
