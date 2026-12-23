package packages

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/source"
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
	dir := t.TempDir()
	if out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "add", "-A").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	commit := exec.CommandContext(t.Context(), "git", "-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "x")
	if out, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	r, err := source.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	snap, err := r.Resolve(t.Context(), slog.New(slog.DiscardHandler), source.Last())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := derive(t.Context(), snap, 0); err == nil || !strings.Contains(err.Error(), "longer than 0s") {
		t.Errorf("derive with no time = %v; want an error that names the limit", err)
	}
}
