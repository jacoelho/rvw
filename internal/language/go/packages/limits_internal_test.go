package packages

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

func treeOf(n int) tree {
	t := tree{paths: map[string]string{}, imports: map[edge]bool{}}
	for i := range n {
		dir := fmt.Sprintf("p%d", i)
		t.paths[dir] = dir
	}
	return t
}

func TestPackageLimitCountsBothTrees(t *testing.T) {
	t.Parallel()
	head := treeOf(maxPackages)
	if g, err := compare(tree{}, head, changes{}); err != nil || len(g.Packages) != 5_000 {
		t.Fatalf("5,000 packages: %d, %v; want all", len(g.Packages), err)
	}
	base := tree{paths: map[string]string{"gone": "gone"}}
	if g, err := compare(base, head, changes{}); err == nil || !strings.Contains(err.Error(), "5001") || len(g.Packages) > 0 {
		t.Errorf("5,001 packages: %d, %v; want none and the count", len(g.Packages), err)
	}
}

func TestImportLimitCountsBothTrees(t *testing.T) {
	t.Parallel()
	fill := func(t tree, n int) {
		for i := range n {
			t.imports[edge{fmt.Sprintf("p%d", i/200), fmt.Sprintf("p%d", 300+i%200)}] = true
		}
	}
	base, head := treeOf(500), treeOf(500)
	fill(head, 50_000)
	if g, err := compare(base, head, changes{}); err != nil || len(g.Imports) != 50_000 {
		t.Fatalf("50,000 imports: %d, %v; want all", len(g.Imports), err)
	}
	base.imports[edge{"p1", "p2"}] = true
	if g, err := compare(base, head, changes{}); err == nil || !strings.Contains(err.Error(), "50000") || len(g.Imports) > 0 {
		t.Errorf("50,001 imports: %d, %v; want none and the limit", len(g.Imports), err)
	}
}

func TestFileWithoutDeclarationsIsBounded(t *testing.T) {
	t.Parallel()
	src := strings.NewReader(strings.Repeat("//\n", 8<<20))
	if _, err := importPaths(src); err == nil || !strings.Contains(err.Error(), "first 16 MiB") || src.Len() < 7<<20 {
		t.Errorf("%d bytes are left of 24 MiB, %v; want an error that names the limit of 16 MiB", src.Len(), err)
	}
}

func TestTimeLimitIsNamed(t *testing.T) {
	t.Parallel()
	r := gittest.NewRepo(t)
	r.Write("a.go", "package a\n")
	r.Commit("a")
	snap := sourcetest.Resolve(t, sourcetest.Open(t, r.Dir), source.Last())
	if _, err := derive(t.Context(), snap, 0); err == nil || !strings.Contains(err.Error(), "longer than 0s") {
		t.Errorf("derive with no time = %v; want an error that names the limit", err)
	}
}
