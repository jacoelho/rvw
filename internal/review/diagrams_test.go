package review_test

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

func diagramsSeed(diagrams ...string) string {
	return `{"diagrams": [` + strings.Join(diagrams, ",\n") + `]}`
}

func diagram(nodes, edges string) string {
	return `{"title": "d", "nodes": [` + nodes + `], "edges": [` + edges + `]}`
}

func TestParseSeedDiagramsDocument(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"empty diagrams":        `{"diagrams": []}`,
		"diagrams not an array": `{"diagrams": {}}`,
		"null diagrams only":    `{"diagrams": null}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := review.ParseSeed(strings.NewReader(doc)); err == nil {
				t.Fatal("ParseSeed accepted the document")
			}
		})
	}
}

// TestStartSeedDiagrams covers REQ-CMT-017: node files are named by display path, a file may be
// in several nodes, a node may have none, and edges refer to nodes by position.
func TestStartSeedDiagrams(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	s, err := startSeed(t, fx, diagramsSeed(
		`{"title": "Flow", "note": "why", "nodes": [
			{"id": "a", "label": "<b>A</b>", "note": "n", "files": ["ren.go", "del.go"]},
			{"id": "b-2", "label": "B", "change": "modified", "files": ["ren.go"]},
			{"id": "human_1", "label": "Human"}],
		 "edges": [{"from": "a", "to": "b-2", "label": "calls", "change": "removed"}, {"from": "b-2", "to": "a"}, {"from": "b-2", "to": "human_1"}]}`,
		diagram(`{"id": "x", "label": "X"}`, ``),
	))
	if err != nil {
		t.Fatal(err)
	}
	ren, del := sourcetest.FileIndex(t, fx.last, pathRenNew), sourcetest.FileIndex(t, fx.last, pathDeleted)
	want := []review.Diagram{
		{
			Title: "Flow", Note: "why",
			Nodes: []review.DiagramNode{
				{ID: "a", Label: "<b>A</b>", Note: "n", Files: []int{ren, del}},
				{ID: "b-2", Label: "B", Change: review.ChangeModified, Files: []int{ren}},
				{ID: "human_1", Label: "Human"},
			},
			Edges: []review.DiagramEdge{{From: 0, To: 1, Label: "calls", Change: review.ChangeRemoved}, {From: 1, To: 0}, {From: 1, To: 2}},
		},
		{Title: "d", Nodes: []review.DiagramNode{{ID: "x", Label: "X"}}},
	}
	if got := s.Diagrams(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Diagrams = %+v; want %+v", got, want)
	}
	if n := len(s.Draft().Comments); n != 0 {
		t.Fatalf("diagrams added %d comments", n)
	}
}

func TestStartRejectsSeedDiagrams(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	node := `{"id": "a", "label": "A"}`
	two := node + `, {"id": "b", "label": "B"}`
	longLabel := strings.Repeat("x", int(review.MaxDiagramLabelBytes)+1)
	tests := map[string]struct{ diagram, problem string }{
		"missing title":        {`{"nodes": [` + node + `], "edges": []}`, "missing title"},
		"blank title":          {`{"title": " ", "nodes": [` + node + `]}`, "blank title"},
		"no nodes":             {diagram(``, ``), "no nodes"},
		"unknown member":       {`{"title": "t", "nodes": [` + node + `], "shape": "box"}`, "shape"},
		"id with a space":      {diagram(`{"id": "a b", "label": "A"}`, ``), "node 1: id"},
		"id over the limit":    {diagram(`{"id": "`+strings.Repeat("i", int(review.MaxNodeIDBytes+1))+`", "label": "A"}`, ``), "node 1: id must be"},
		"missing id":           {diagram(`{"label": "A"}`, ``), "node 1: missing id"},
		"duplicate id":         {diagram(node+`, {"id": "a", "label": "B"}`, ``), "node 2: id \"a\" is node 1's"},
		"blank label":          {diagram(`{"id": "a", "label": "  "}`, ``), "node 1: blank label"},
		"label over the limit": {diagram(`{"id": "a", "label": "`+longLabel+`"}`, ``), "label is 101 bytes"},
		"label with a newline": {diagram(`{"id": "a", "label": "a\nb"}`, ``), "control character"},
		"edge to unknown node": {diagram(two, `{"from": "a", "to": "c"}`), "edge 1: to \"c\" names no node"},
		"edge to itself":       {diagram(two, `{"from": "a", "to": "a"}`), "edge 1: joins node \"a\" to itself"},
		"duplicate edge":       {diagram(two, `{"from": "a", "to": "b"}, {"from": "a", "to": "b", "label": "x"}`), "edge 2: joins the nodes edge 1 joins"},
		"edge label blank":     {diagram(two, `{"from": "a", "to": "b", "label": ""}`), "edge 1: blank label"},
		"edge marked modified": {diagram(two, `{"from": "a", "to": "b", "change": "modified"}`), `edge 1: change "modified" is not added, removed`},
		"unknown node change":  {diagram(`{"id": "a", "label": "A", "change": "renamed"}`, ``), `node 1: change "renamed" is not added, removed, modified`},
		"file named twice":     {diagram(`{"id": "a", "label": "A", "files": ["a.go", "a.go"]}`, ``), "named twice"},
		"unknown path":         {diagram(`{"id": "a", "label": "A", "files": ["missing.go"]}`, ``), "node 1: \"missing.go\" is not a changed file"},
		"renamed old path":     {diagram(`{"id": "a", "label": "A", "files": ["old.go"]}`, ``), `name it "ren.go"`},
		"too many nodes":       {diagram(manyNodes(review.MaxDiagramNodes+1), ``), "61 nodes; the limit is 60"},
		"too many edges":       {diagram(manyNodes(20), manyEdges(review.MaxDiagramEdges+1)), "151 edges; the limit is 150"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := openStore(t, t.TempDir(), review.DraftKey(fx.last))
			_, _, err := review.Start(t.Context(), st, fx.last, review.Fresh{Seed: parseSeed(t, diagramsSeed(
				diagram(node, ``), tt.diagram))})
			assertStepProblems(t, err, "diagram 2: ")
			assertStepProblems(t, err, tt.problem)
			if fileExists(t, st.Path()) {
				t.Fatal("a rejected seed wrote a draft")
			}
		})
	}
}

func manyNodes(n int) string {
	nodes := make([]string, n)
	for k := range nodes {
		nodes[k] = fmt.Sprintf(`{"id": "n%d", "label": "N"}`, k)
	}
	return strings.Join(nodes, ",")
}

// manyEdges joins n distinct ordered pairs of the nodes manyNodes(20) makes.
func manyEdges(n int) string {
	var edges []string
	for from := 0; from < 20 && len(edges) < n; from++ {
		for to := 0; to < 20 && len(edges) < n; to++ {
			if from != to {
				edges = append(edges, fmt.Sprintf(`{"from": "n%d", "to": "n%d"}`, from, to))
			}
		}
	}
	return strings.Join(edges, ",")
}

func TestStartSeedDiagramCountLimit(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	diagrams := make([]string, review.MaxDiagrams+1)
	for k := range diagrams {
		diagrams[k] = diagram(`{"id": "a", "label": "A"}`, ``)
	}
	_, err := startSeed(t, fx, diagramsSeed(diagrams...))
	se, ok := errors.AsType[*review.SeedError](err)
	if !ok || !slices.ContainsFunc(se.Problems, func(p string) bool { return strings.Contains(p, "seed has 11 diagrams") }) {
		t.Fatalf("err = %v; want it to name the diagram limit", err)
	}
}

// TestStartPlacesSeedDiagramsOnARestoredDraft covers REQ-CMT-017 and REQ-DRF-003: with a draft
// restored, a node path that places nowhere is dropped and reported, and its node stays.
func TestStartPlacesSeedDiagramsOnARestoredDraft(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	dir := t.TempDir()
	s, _ := fx.start(t, dir, review.Seed{})
	if err := s.SetSummary("kept"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	st := openStore(t, dir, review.DraftKey(fx.last))
	s, o, err := review.Start(t.Context(), st, fx.last, review.Fresh{Seed: parseSeed(t, diagramsSeed(
		diagram(`{"id": "a", "label": "A", "files": ["missing.go"]}, {"id": "b", "label": "B", "files": ["old.go", "a.go"]}`,
			`{"from": "a", "to": "b"}`)))})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if got, want := o.DroppedSeedPaths(), []string{"missing.go"}; !slices.Equal(got, want) {
		t.Errorf("DroppedSeedPaths = %q; want %q", got, want)
	}
	want := []review.Diagram{{
		Title: "d",
		Nodes: []review.DiagramNode{{ID: "a", Label: "A"}, {ID: "b", Label: "B", Files: []int{sourcetest.FileIndex(t, fx.last, pathRenNew), sourcetest.FileIndex(t, fx.last, pathA)}}},
		Edges: []review.DiagramEdge{{From: 0, To: 1}},
	}}
	if got := s.Diagrams(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Diagrams = %+v; want %+v", got, want)
	}
}

// TestRefreshPlacesDiagrams covers REQ-SES-017: a renamed file stays in its node, and a node whose
// only file left the change keeps its label and edges.
func TestRefreshPlacesDiagrams(t *testing.T) {
	t.Parallel()
	r := newRefreshRepo(t)
	dir := t.TempDir()
	snap := r.snapshot(t)
	st := openStore(t, dir, review.DraftKey(snap))
	s, _, err := review.Start(t.Context(), st, snap, review.Fresh{Seed: parseSeed(t, diagramsSeed(
		diagram(`{"id": "g", "label": "G", "files": ["gone.txt"]}, {"id": "o", "label": "O", "files": ["old.txt", "a.txt"]}`,
			`{"from": "g", "to": "o", "label": "l"}`)))})
	if err != nil {
		t.Fatal(err)
	}
	write(r.git, "gone.txt", numbered("gone", 5))
	if err := os.Rename(r.git.Path("old.txt"), r.git.Path("new.txt")); err != nil {
		t.Fatal(err)
	}
	next := r.snapshot(t)
	if _, err := s.Refresh(t.Context(), next, returns(openStore(t, dir, review.DraftKey(next)))); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	want := []review.Diagram{{
		Title: "d",
		Nodes: []review.DiagramNode{{ID: "g", Label: "G"}, {ID: "o", Label: "O", Files: []int{sourcetest.FileIndex(t, next, "new.txt"), sourcetest.FileIndex(t, next, "a.txt")}}},
		Edges: []review.DiagramEdge{{From: 0, To: 1, Label: "l"}},
	}}
	if got := s.Diagrams(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Diagrams = %+v; want %+v", got, want)
	}
}

// TestStartRejectsSeedDiagramNodeOnce covers REQ-CMT-004: a node with a problem is reported once,
// not again by each edge that names it.
func TestStartRejectsSeedDiagramNodeOnce(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	st := openStore(t, t.TempDir(), review.DraftKey(fx.last))
	_, _, err := review.Start(t.Context(), st, fx.last, review.Fresh{Seed: parseSeed(t, diagramsSeed(
		diagram(`{"id": "a", "label": "A"}, {"id": "b", "label": " "}`, `{"from": "a", "to": "b"}, {"from": "b", "to": "a"}`)))})
	assertStepProblems(t, err, "node 2: blank label")
	if err != nil && strings.Contains(err.Error(), "names no node") {
		t.Errorf("edges naming the broken node add problems: %v", err)
	}
}
