package diagramview_test

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
)

func randomDiagram(r *rand.Rand, nodes, edges int) reviewapi.Diagram {
	d := reviewapi.Diagram{Title: "Random"}
	changes := []string{"", "", "added", "removed", "modified"}
	for i := range nodes {
		label := fmt.Sprintf("n%d%s", i, strings.Repeat("x", r.IntN(9)))
		d.Nodes = append(d.Nodes, reviewapi.Node{Label: label, Change: changes[r.IntN(len(changes))]})
	}
	for i := range edges {
		from := r.IntN(nodes)
		e := reviewapi.Edge{From: from, To: (from + 1 + r.IntN(nodes-1)) % nodes, Change: changes[r.IntN(4)]}
		if r.IntN(2) == 0 {
			e.Label = fmt.Sprintf("e%d", i)
		}
		d.Edges = append(d.Edges, e)
	}
	return d
}

type cell struct{ x, y int }

func (c cell) plus(step cell) cell { return cell{c.x + step.x, c.y + step.y} }

var (
	right = cell{1, 0}
	left  = cell{-1, 0}
	up    = cell{0, -1}
	down  = cell{0, 1}

	corners = map[rune][2]cell{'┐': {left, down}, '┘': {left, up}, '┌': {right, down}, '└': {right, up}}
	heads   = map[rune]cell{'▶': right, '◀': left, '▲': up, '▼': down}
	starts  = map[rune]cell{'├': right, '┤': left, '┴': up, '┬': down}
)

// picture is a drawing read back from the screen: its cells, and the node whose box takes a cell.
type picture struct {
	rows [][]rune
	node map[cell]int
}

func (p picture) at(c cell) rune {
	if c.y < 0 || c.y >= len(p.rows) || c.x < 0 || c.x >= len(p.rows[c.y]) {
		return ' '
	}
	return p.rows[c.y][c.x]
}

// goesOn reports whether a line that reaches the arrowhead at c continues behind it.
func (p picture) goesOn(c, step cell) bool {
	next := p.at(c.plus(step))
	if turn, ok := corners[next]; ok {
		back := cell{-step.x, -step.y}
		return turn[0] == back || turn[1] == back
	}
	if step.y == 0 {
		return strings.ContainsRune("─┄┼▲▼", next)
	}
	return strings.ContainsRune("│┆┼◀▶", next)
}

func isSide(r rune) bool { return strings.ContainsRune("│├┤", r) }

func readPicture(t *testing.T, d reviewapi.Diagram, text string) picture {
	t.Helper()
	p := picture{node: make(map[cell]int)}
	for line := range strings.SplitSeq(text, "\n") {
		p.rows = append(p.rows, []rune(line))
	}
	for i, n := range d.Nodes {
		sign := map[string]string{"added": "+ ", "removed": "- ", "modified": "~ "}[n.Change]
		inside := []rune(" " + sign + n.Label + " ")
		found := false
		for y, row := range p.rows {
			for x := 0; x+len(inside)+1 < len(row) && !found; x++ {
				end := x + len(inside) + 1
				if !slices.Equal(row[x+1:end], inside) || !isSide(row[x]) || !isSide(row[end]) {
					continue
				}
				found = true
				top, bottom := y-1, y+1
				for isSide(p.at(cell{x, top})) {
					top--
				}
				for isSide(p.at(cell{x, bottom})) {
					bottom++
				}
				for _, c := range []struct {
					at   cell
					want rune
				}{{cell{x, top}, '┌'}, {cell{end, top}, '┐'}, {cell{x, bottom}, '└'}, {cell{end, bottom}, '┘'}} {
					if got := p.at(c.at); got != c.want {
						t.Fatalf("the box of %q has the corner %q, want %q:\n%s", n.Label, got, c.want, text)
					}
				}
				for by := top; by <= bottom; by++ {
					for bx := x; bx <= end; bx++ {
						p.node[cell{bx, by}] = i
					}
				}
			}
		}
		if !found {
			t.Fatalf("node %q has no box:\n%s", n.Label, text)
		}
	}
	return p
}

type line struct{ from, to int }

// lines returns the edges that a reader sees, by following each line from the box where it starts to its arrowhead.
// A line goes straight on where it crosses another one or its arrowhead, and behind its label.
func (p picture) lines(t *testing.T) []line {
	t.Helper()
	var out []line
	for at, from := range p.node {
		step, ok := starts[p.at(at)]
		if !ok {
			continue
		}
		for next := at.plus(step); ; next = next.plus(step) {
			if to, box := p.node[next]; box || p.at(next) == ' ' && p.at(next.plus(step)) == ' ' {
				t.Errorf("the line from node %d ends at %v without an arrowhead (box %d, %t)", from, next, to, box)
				break
			}
			if head, ok := heads[p.at(next)]; ok && (head == step || !p.goesOn(next, step)) {
				to, box := p.node[next.plus(head)]
				if !box {
					t.Errorf("the arrowhead at %v points at no box", next)
				}
				out = append(out, line{from, to})
				break
			}
			if turn, ok := corners[p.at(next)]; ok {
				back := cell{-step.x, -step.y}
				switch back {
				case turn[0]:
					step = turn[1]
				case turn[1]:
					step = turn[0]
				default:
					t.Errorf("the line from node %d breaks at %v", from, next)
				}
			}
		}
	}
	return out
}

func compareLines(a, b line) int { return cmp.Or(a.from-b.from, a.to-b.to) }

func TestLinesShowExactlyTheEdges(t *testing.T) {
	t.Parallel()
	for seed := range uint64(200) {
		r := rand.New(rand.NewPCG(seed, 0))
		nodes := 2 + r.IntN(12)
		d := randomDiagram(r, nodes, r.IntN(2*nodes))
		_, text := drawn(d, 1500, 300)
		var want []line
		for _, e := range d.Edges {
			want = append(want, line{e.From, e.To})
			if !strings.Contains(text, " "+e.Label+" ") {
				t.Errorf("seed %d: the label %q is missing", seed, e.Label)
			}
		}
		got := readPicture(t, d, text).lines(t)
		slices.SortFunc(got, compareLines)
		slices.SortFunc(want, compareLines)
		if !slices.Equal(got, want) {
			t.Errorf("seed %d: the lines show the edges %v, want %v", seed, got, want)
		}
		if t.Failed() {
			t.Fatal(text)
		}
	}
}

func BenchmarkLargest(b *testing.B) {
	d := randomDiagram(rand.New(rand.NewPCG(1, 2)), 60, 150)
	for b.Loop() {
		drawn(d, 100, 30)
	}
}
