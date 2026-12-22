package diagramview_test

import (
	"fmt"
	"maps"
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

var sides = map[rune][]cell{
	'─': {{-1, 0}, {1, 0}}, '┄': {{-1, 0}, {1, 0}}, '►': {{-1, 0}, {1, 0}}, '◄': {{-1, 0}, {1, 0}},
	'│': {{0, -1}, {0, 1}}, '┆': {{0, -1}, {0, 1}},
	'┐': {{-1, 0}, {0, 1}}, '┘': {{-1, 0}, {0, -1}}, '┌': {{1, 0}, {0, 1}}, '└': {{1, 0}, {0, -1}},
	'┬': {{-1, 0}, {1, 0}, {0, 1}}, '┴': {{-1, 0}, {1, 0}, {0, -1}},
	'┤': {{0, -1}, {0, 1}, {-1, 0}}, '├': {{0, -1}, {0, 1}, {1, 0}}, '┼': {{-1, 0}, {1, 0}, {0, -1}, {0, 1}},
}

// picture is a drawing read back from the screen: its cells, and the node whose box takes a cell.
type picture struct {
	rows [][]rune
	node map[cell]int
}

func readPicture(t *testing.T, d reviewapi.Diagram, text string) picture {
	t.Helper()
	p := picture{node: make(map[cell]int)}
	for line := range strings.SplitSeq(text, "\n") {
		p.rows = append(p.rows, []rune(line))
	}
	for i, n := range d.Nodes {
		sign := map[string]string{"added": "+ ", "removed": "- ", "modified": "~ "}[n.Change]
		inside := []rune("│ " + sign + n.Label + " │")
		found := false
		for y, row := range p.rows {
			for x := 0; x+len(inside) <= len(row) && !found; x++ {
				if !slices.Equal(row[x:x+len(inside)], inside) {
					continue
				}
				found = true
				right, bottom := x+len(inside)-1, y+1
				for p.at(cell{x, bottom}) == '│' {
					bottom++
				}
				for _, c := range []struct {
					at   cell
					want rune
				}{{cell{x, y - 1}, '┌'}, {cell{right, y - 1}, '┐'}, {cell{x, bottom}, '└'}, {cell{right, bottom}, '┘'}} {
					if got := p.at(c.at); got != c.want {
						t.Fatalf("the box of %q has the corner %q, want %q:\n%s", n.Label, got, c.want, text)
					}
				}
				for by := y - 1; by <= bottom; by++ {
					for bx := x; bx <= right; bx++ {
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

func (p picture) at(c cell) rune {
	if c.y < 0 || c.y >= len(p.rows) || c.x < 0 || c.x >= len(p.rows[c.y]) {
		return ' '
	}
	return p.rows[c.y][c.x]
}

func (p picture) sides(c cell) []cell {
	if s, ok := sides[p.at(c)]; ok || p.at(c) == ' ' && !p.inLabel(c) {
		return s
	}
	return sides['─']
}

func (p picture) inLabel(c cell) bool {
	for _, x := range []int{c.x - 1, c.x + 1} {
		if r := p.at(cell{x, c.y}); r != ' ' && sides[r] == nil {
			return true
		}
	}
	return false
}

type line struct{ from, to int }

// lines returns the edges that a reader sees: from every node where a line starts to each at which an arrowhead
// of that line points. A line goes on behind another that crosses it.
func (p picture) lines() map[line]bool {
	out, seen := make(map[line]bool), make(map[cell]bool)
	for at := range p.node {
		for _, step := range []int{-1, 1} {
			first := cell{at.x + step, at.y}
			if _, box := p.node[first]; box || seen[first] || !slices.Contains(p.sides(first), cell{-step, 0}) {
				continue
			}
			from, to := p.follow(first, seen)
			for f := range from {
				for t := range to {
					out[line{f, t}] = true
				}
			}
		}
	}
	return out
}

func (p picture) follow(first cell, seen map[cell]bool) (from, to map[int]bool) {
	from, to = make(map[int]bool), make(map[int]bool)
	open := []cell{first}
	for len(open) > 0 {
		at := open[len(open)-1]
		open = open[:len(open)-1]
		if seen[at] {
			continue
		}
		seen[at] = true
		for _, step := range p.sides(at) {
			next := cell{at.x + step.x, at.y + step.y}
			for _, box := p.node[next]; !box && step.y == 0 && strings.ContainsRune("│┆", p.at(next)); _, box = p.node[next] {
				next.x += step.x
			}
			n, box := p.node[next]
			switch head := p.at(at); {
			case !box:
				open = append(open, next)
			case head == '►' && step.x > 0, head == '◄' && step.x < 0:
				to[n] = true
			default:
				from[n] = true
			}
		}
	}
	return from, to
}

func TestLinesShowExactlyTheEdges(t *testing.T) {
	t.Parallel()
	for seed := range uint64(500) {
		r := rand.New(rand.NewPCG(seed, 0))
		nodes := 2 + r.IntN(12)
		d := randomDiagram(r, nodes, r.IntN(2*nodes))
		_, text := drawn(d, 1500, 300)
		want := make(map[line]bool)
		for _, e := range d.Edges {
			want[line{e.From, e.To}] = true
			if !strings.Contains(text, " "+e.Label+" ") {
				t.Errorf("seed %d: the label %q is missing", seed, e.Label)
			}
		}
		if got := readPicture(t, d, text).lines(); !maps.Equal(got, want) {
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
