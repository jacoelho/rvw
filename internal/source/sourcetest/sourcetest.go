// Package sourcetest opens repositories and resolves snapshots for tests.
package sourcetest

import (
	"log/slog"
	"testing"

	"github.com/jacoelho/rvw/internal/source"
)

// Open opens the repository in dir and closes it, with its snapshots, at cleanup.
func Open(tb testing.TB, dir string) *source.Repo {
	tb.Helper()
	repo, err := source.Open(tb.Context(), dir)
	if err != nil {
		tb.Fatalf("open %s: %v", dir, err)
	}
	tb.Cleanup(func() {
		if err := repo.Close(); err != nil {
			tb.Errorf("close the repository: %v", err)
		}
	})
	return repo
}

// Resolve resolves src in repo.
func Resolve(tb testing.TB, repo *source.Repo, src source.Source) *source.Snapshot {
	tb.Helper()
	snap, err := repo.Resolve(tb.Context(), slog.New(slog.DiscardHandler), src)
	if err != nil {
		tb.Fatalf("resolve %s: %v", src, err)
	}
	return snap
}

// Branch is source.Branch for a base ref the test knows is valid.
func Branch(tb testing.TB, baseRef string, head source.Head) source.Source {
	tb.Helper()
	src, err := source.Branch(baseRef, head)
	if err != nil {
		tb.Fatal(err)
	}
	return src
}

// FileIndex returns the index of the changed file shown as path.
func FileIndex(tb testing.TB, snap *source.Snapshot, path string) int {
	tb.Helper()
	for i := range snap.FileCount() {
		if f := snap.File(i); f.Path() == path {
			return i
		}
	}
	tb.Fatalf("no changed file %q", path)
	return -1
}
