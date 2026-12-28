package source

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"path"
	"slices"
)

// VendoredDir returns changed file i's vendored directory without a trailing slash, or "" when
// the file is not vendored. It panics unless 0 <= i < FileCount().
//
// A vendored directory is a directory of the file's displayed path, not its own name, that is
// named exactly node_modules, or named exactly vendor with a regular file go.sum beside it (a Go
// module's vendor directory). go.sum is looked up in the displayed side's tree: the head tree, or
// the base tree for a deleted file. The outermost such directory wins, so each Go module's
// vendor directory is its own vendored directory.
func (s *Snapshot) VendoredDir(i int) string { return s.vendored[i] }

// vendoredDirs computes VendoredDir for every file: one ls-tree per tree, batched by pathspec
// size, over the go.sum candidates beside every vendor directory.
func (s *Snapshot) vendoredDirs(ctx context.Context) ([]string, error) {
	// goSum[side][p] reports whether p is a regular file in side's tree; keys are the candidates.
	goSum := map[Side]map[string]bool{SideNew: {}, SideOld: {}}
	for _, f := range s.files {
		for dir := range parentDirs(f.Path()) {
			if path.Base(dir) == "vendor" {
				goSum[f.displayedSide()][goSumBeside(dir)] = false
			}
		}
	}
	for _, side := range []Side{SideNew, SideOld} {
		if err := s.Tree(side).markRegularFiles(ctx, goSum[side]); err != nil {
			return nil, fmt.Errorf("find go.sum files: %w", err)
		}
	}
	out := make([]string, len(s.files))
	for i, f := range s.files {
		out[i] = vendoredDir(f.Path(), goSum[f.displayedSide()])
	}
	return out, nil
}

// parentDirs yields the directories that p, a slash-separated path, is in, outermost first.
func parentDirs(p string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := range len(p) {
			if p[i] == '/' && !yield(p[:i]) {
				return
			}
		}
	}
}

// goSumBeside returns the path of the go.sum file in vendor directory dir's parent.
func goSumBeside(dir string) string {
	if parent := path.Dir(dir); parent != "." {
		return parent + "/go.sum"
	}
	return "go.sum"
}

// vendoredDir is VendoredDir's rule for one displayed path, given which go.sum paths are
// regular files in the displayed side's tree.
func vendoredDir(p string, goSum map[string]bool) string {
	for dir := range parentDirs(p) {
		switch path.Base(dir) {
		case "node_modules":
			return dir
		case "vendor":
			if goSum[goSumBeside(dir)] {
				return dir
			}
		}
	}
	return ""
}

// markRegularFiles sets paths[p] for every key p that is a regular file in the tree. It asks for no
// sizes, so a blob absent locally does not fail it.
func (t Tree) markRegularFiles(ctx context.Context, paths map[string]bool) error {
	return pathspecBatches(slices.Sorted(maps.Keys(paths)), func(batch []string) error {
		return t.list(ctx, batch, listOptions{}, func(e treeEntry) error {
			if _, want := paths[e.path]; want && e.mode.regular() {
				paths[e.path] = true
			}
			return nil
		})
	})
}
