package importgraph_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/importgraph"
)

func pkg(dir string, change reviewapi.PackageChange) reviewapi.GoPackage {
	return reviewapi.GoPackage{Path: "example.com/m/" + dir, Dir: dir, Change: change}
}

func labels(d reviewapi.Diagram) []string {
	var out []string
	for _, n := range d.Nodes {
		out = append(out, n.Label)
	}
	return out
}

func TestDiagramDrawsSevenNeighboursChangedImportsFirst(t *testing.T) {
	t.Parallel()
	reply := reviewapi.PackageGraph{Packages: []reviewapi.GoPackage{pkg("hub", "changed")}}
	for i := range 10 {
		change := reviewapi.PackageChange("")
		if i == 8 {
			change = "changed"
		}
		reply.Packages = append(reply.Packages, pkg(fmt.Sprintf("in%d", i), change))
		im := reviewapi.PackageImport{From: i + 1, To: 0}
		if i == 9 {
			im.Change = "added"
		}
		reply.Imports = append(reply.Imports, im)
	}
	d, _ := importgraph.New(reply).Diagram(0)
	want := []string{"hub", "in9", "in8", "in0", "in1", "in2", "in3", "in4", "3 more importers"}
	if got := labels(d); !slices.Equal(got, want) {
		t.Errorf("the nodes are %q, want %q", got, want)
	}
	if want := (reviewapi.Edge{From: 1, To: 0, Change: "added"}); d.Edges[0] != want {
		t.Errorf("the first edge is %+v, want %+v", d.Edges[0], want)
	}
}

func TestDiagramDrawsAPackageOnBothSidesOnce(t *testing.T) {
	t.Parallel()
	d, _ := importgraph.New(reviewapi.PackageGraph{
		Packages: []reviewapi.GoPackage{pkg("a", "changed"), pkg("b", "changed")},
		Imports:  []reviewapi.PackageImport{{From: 0, To: 1, Change: "removed"}, {From: 1, To: 0, Change: "added"}},
	}).Diagram(0)
	want := []reviewapi.Edge{{From: 1, To: 0, Change: "added"}, {From: 0, To: 1, Change: "removed"}}
	if got := labels(d); !slices.Equal(got, []string{"a", "b"}) || !slices.Equal(d.Edges, want) {
		t.Errorf("the diagram has nodes %q and edges %+v, want a and b with %+v", got, d.Edges, want)
	}
}

func TestRootPackageIsNamedByItsImportPath(t *testing.T) {
	t.Parallel()
	if got := importgraph.Name(reviewapi.GoPackage{Path: "example.com/tool", Dir: "."}); got != "tool" {
		t.Errorf("the name is %q, want tool", got)
	}
}
