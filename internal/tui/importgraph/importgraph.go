// Package importgraph draws one Go package among the packages that import it and those that it imports.
package importgraph

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"

	"github.com/jacoelho/rvw/internal/reviewapi"
)

// Side is on which side of a package its neighbours are.
type Side uint8

// The sides of a package. Its importers are drawn left of it and its imports right of it.
const (
	Importers Side = iota
	Imports
)

// Of names a number of packages on a side.
func (s Side) Of(n int) string {
	name := "import"
	if s == Importers {
		name = "importer"
	}
	if n != 1 {
		name += "s"
	}
	return name
}

// Neighbour is a package at the other end of an import. Change is that of the import.
type Neighbour struct {
	Change  reviewapi.PackageChange
	Package int
}

// Graph is a package graph with the neighbours of each package.
type Graph struct {
	packages []reviewapi.GoPackage
	near     [][2]neighbours
	changed  int
}

type neighbours struct {
	count string
	list  []Neighbour
}

// New returns the graph of a complete reply. Graph keeps its packages, so the caller must not change them.
func New(reply reviewapi.PackageGraph) *Graph {
	g := &Graph{packages: reply.Packages, near: make([][2]neighbours, len(reply.Packages))}
	for _, im := range reply.Imports {
		out, in := &g.near[im.From][Imports], &g.near[im.To][Importers]
		out.list = append(out.list, Neighbour{Package: im.To, Change: im.Change})
		in.list = append(in.list, Neighbour{Package: im.From, Change: im.Change})
	}
	for i, p := range g.packages {
		if p.Change != "" {
			g.changed++
		}
		for side := range g.near[i] {
			n := &g.near[i][side]
			slices.SortFunc(n.list, g.compare)
			n.count = count(n.list)
		}
	}
	return g
}

// compare puts the changed imports first, then the changed packages, then the others by path (REQ-PKG-006).
func (g *Graph) compare(a, b Neighbour) int {
	rank := func(n Neighbour) int {
		switch {
		case n.Change != "":
			return 0
		case g.packages[n.Package].Change != "":
			return 1
		}
		return 2
	}
	return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(g.packages[a.Package].Path, g.packages[b.Package].Path))
}

// Package returns a package of the graph.
func (g *Graph) Package(p int) reviewapi.GoPackage { return g.packages[p] }

// Changed returns how many packages are added, removed or changed.
func (g *Graph) Changed() int { return g.changed }

// Neighbours returns the packages on a side of p in the order they are drawn. The caller must not change them.
func (g *Graph) Neighbours(p int, side Side) []Neighbour { return g.near[p][side].list }

// Count says how many neighbours p has on a side after the change, and how many of them the change added
// and removed.
func (g *Graph) Count(p int, side Side) string { return g.near[p][side].count }

func count(list []Neighbour) string {
	added, removed := 0, 0
	for _, n := range list {
		switch n.Change {
		case reviewapi.PackageAdded:
			added++
		case reviewapi.PackageRemoved:
			removed++
		case reviewapi.PackageChanged:
		}
	}
	total := len(list) - removed
	switch {
	case added > 0 && removed > 0:
		return fmt.Sprintf("%d (+%d -%d)", total, added, removed)
	case added > 0:
		return fmt.Sprintf("%d (+%d)", total, added)
	case removed > 0:
		return fmt.Sprintf("%d (-%d)", total, removed)
	}
	return strconv.Itoa(total)
}

// Node returns a package as a node of a diagram.
func (g *Graph) Node(p int) reviewapi.Node {
	of := g.packages[p]
	return reviewapi.Node{Label: Name(of), Change: string(of.Change), Files: of.Files}
}

// Name returns the directory of a package, which its files share. The root package has only its import path to
// name it.
func Name(p reviewapi.GoPackage) string {
	if p.Dir == "." {
		return path.Base(p.Path)
	}
	return p.Dir
}

// mostDrawn is how many neighbours are drawn on each side (REQ-PKG-006).
const mostDrawn = 7

// Diagram returns the drawing of p, which is its first node, with its neighbours. at holds the node of each
// drawn package.
func (g *Graph) Diagram(p int) (d reviewapi.Diagram, at map[int]int) {
	d = reviewapi.Diagram{Title: Name(g.packages[p]), Nodes: []reviewapi.Node{g.Node(p)}}
	at = map[int]int{p: 0}
	for _, side := range []Side{Importers, Imports} {
		join := func(node int, change reviewapi.PackageChange) {
			e := reviewapi.Edge{From: node, To: 0, Change: string(change)}
			if side == Imports {
				e.From, e.To = 0, node
			}
			d.Edges = append(d.Edges, e)
		}
		list := g.Neighbours(p, side)
		drawn := min(mostDrawn, len(list))
		for _, n := range list[:drawn] {
			node, ok := at[n.Package]
			if !ok {
				node = len(d.Nodes)
				at[n.Package] = node
				d.Nodes = append(d.Nodes, g.Node(n.Package))
			}
			join(node, n.Change)
		}
		if rest := len(list) - drawn; rest > 0 {
			d.Nodes = append(d.Nodes, reviewapi.Node{Label: fmt.Sprintf("%d more %s", rest, side.Of(rest))})
			join(len(d.Nodes)-1, "")
		}
	}
	return d, at
}
