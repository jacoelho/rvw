// Package packages derives which Go packages of a snapshot import which, and marks the change on them
// (REQ-PKG-001). It reads the import declarations through Git and never runs the Go toolchain.
package packages

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/modfile"

	"github.com/jacoelho/rvw/internal/source"
)

// The limits of one derivation (REQ-PKG-002).
const (
	maxPackages = 5_000
	maxImports  = 50_000
	maxTime     = 30 * time.Second
	maxRead     = 16 << 20 // of one file
)

// Change says how a package or an import differs between the two trees.
type Change string

// The changes. An import is never Changed.
const (
	Unchanged Change = ""
	Added     Change = "added"
	Removed   Change = "removed"
	Changed   Change = "changed"
)

// Package is a directory that holds Go files in at least one tree.
type Package struct {
	// Path is the import path, or the directory when no go.mod is above it.
	Path   string
	Dir    string // "." for the root
	Change Change
	// Files are the changed Go files directly in Dir, tests included, by index in the snapshot.
	Files []int
}

// Import says that package From imports package To, both by index in Graph.Packages.
type Import struct {
	Change   Change
	From, To int
}

// Graph is the packages of both trees, by path, and the imports between them.
type Graph struct {
	Packages []Package
	Imports  []Import
}

// Start returns the packages a client shows at first (REQ-PKG-005): those with a change and both ends of
// each changed import. Those with a changed import come first.
func (g Graph) Start() []int {
	atChangedImport := make([]bool, len(g.Packages))
	for _, im := range g.Imports {
		if im.Change != Unchanged {
			atChangedImport[im.From], atChangedImport[im.To] = true, true
		}
	}
	var first, rest []int
	for i, p := range g.Packages {
		switch {
		case atChangedImport[i]:
			first = append(first, i)
		case p.Change != Unchanged:
			rest = append(rest, i)
		}
	}
	return append(first, rest...)
}

// Eligible reports whether the snapshot changes, adds or removes a Go package.
func Eligible(snap *source.Snapshot) bool {
	return len(changedFiles(snap).packages) > 0
}

// Derive returns the package graph of the snapshot. Past a limit it returns an error and no graph.
func Derive(ctx context.Context, snap *source.Snapshot) (Graph, error) {
	return derive(ctx, snap, maxTime)
}

func derive(ctx context.Context, snap *source.Snapshot, limit time.Duration) (Graph, error) {
	timed, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	g, err := read(timed, snap)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return Graph{}, fmt.Errorf("reading the Go imports took longer than %s", limit)
	}
	return g, err
}

func read(ctx context.Context, snap *source.Snapshot) (Graph, error) {
	var listed [2][]source.TreeFile
	seen := map[string]bool{}
	var blobs []source.TreeFile
	modules := map[string]string{} // go.mod blob to module path
	for k, side := range []source.Side{source.SideOld, source.SideNew} {
		files, err := snap.Tree(side).RegularFiles(ctx, func(p string) bool { return packageFile(p) || moduleFile(p) })
		if err != nil {
			return Graph{}, err
		}
		if err := checkPackages(files); err != nil {
			return Graph{}, err
		}
		listed[k] = files
		for _, f := range files {
			if moduleFile(f.Path) {
				modules[f.Blob] = ""
			}
			if !seen[f.Blob] {
				seen[f.Blob] = true
				blobs = append(blobs, f)
			}
		}
	}
	imports := make(map[string][]string, len(blobs))
	err := snap.ReadBlobs(ctx, blobs, func(f source.TreeFile, body io.Reader) error {
		if _, ok := modules[f.Blob]; ok {
			data, err := io.ReadAll(io.LimitReader(body, maxRead))
			modules[f.Blob] = modfile.ModulePath(data)
			return err
		}
		paths, err := importPaths(body)
		if err != nil {
			return fmt.Errorf("%s: %w", f.Path, err)
		}
		imports[f.Blob] = paths
		return nil
	})
	if err != nil {
		return Graph{}, err
	}
	base, err := newTree(listed[0], modules, imports)
	if err != nil {
		return Graph{}, err
	}
	head, err := newTree(listed[1], modules, imports)
	if err != nil {
		return Graph{}, err
	}
	return compare(base, head, changedFiles(snap))
}

func checkPackages(files []source.TreeFile) error {
	dirs := map[string]bool{}
	for _, f := range files {
		if packageFile(f.Path) {
			dirs[path.Dir(f.Path)] = true
		}
	}
	return packageLimit(len(dirs))
}

func packageLimit(n int) error {
	if n > maxPackages {
		return fmt.Errorf("the repository has %d Go packages, and the graph is limited to %d", n, maxPackages)
	}
	return nil
}

// packageFile reports whether p makes its directory a Go package.
func packageFile(p string) bool {
	return goFile(p) && !strings.HasSuffix(p, "_test.go")
}

func goFile(p string) bool { return strings.HasSuffix(p, ".go") && inScope(p) }

func moduleFile(p string) bool { return path.Base(p) == "go.mod" && inScope(p) }

func inScope(p string) bool {
	for dir := range strings.SplitSeq(path.Dir(p), "/") {
		if dir == "vendor" || dir == "testdata" {
			return false
		}
	}
	return true
}

// changes are the snapshot's changed files by the directory of a path they have or had.
type changes struct {
	files    map[string][]int // Go files, tests included
	packages map[string]bool  // directories with a changed file that is not a test
}

func changedFiles(snap *source.Snapshot) changes {
	c := changes{files: map[string][]int{}, packages: map[string]bool{}}
	for i := range snap.FileCount() {
		f := snap.File(i)
		for _, side := range []source.Side{source.SideOld, source.SideNew} {
			p, ok := f.RegularPath(side)
			if !ok || !goFile(p) {
				continue
			}
			dir := path.Dir(p)
			if at := c.files[dir]; len(at) == 0 || at[len(at)-1] != i {
				c.files[dir] = append(at, i)
			}
			if packageFile(p) {
				c.packages[dir] = true
			}
		}
	}
	return c
}

type edge struct{ from, to string }

// tree is the packages of one tree, by directory.
type tree struct {
	paths   map[string]string // directory to import path
	imports map[edge]bool
}

func newTree(files []source.TreeFile, modules map[string]string, imports map[string][]string) (tree, error) {
	roots := map[string]string{} // directory of a go.mod to its module path
	for _, f := range files {
		if m := modules[f.Blob]; moduleFile(f.Path) && m != "" {
			roots[path.Dir(f.Path)] = m
		}
	}
	t := tree{paths: map[string]string{}, imports: map[edge]bool{}}
	rootOf := map[string]string{}
	byPath := map[string][]string{} // import path to directories
	for _, f := range files {
		dir := path.Dir(f.Path)
		if _, ok := t.paths[dir]; ok || !packageFile(f.Path) {
			continue
		}
		p, root := importPath(roots, dir)
		t.paths[dir], rootOf[dir] = p, root
		// An import path without a dot in its first element names the standard library, unless a module has it.
		if first, _, _ := strings.Cut(p, "/"); root != "" || strings.Contains(first, ".") {
			byPath[p] = append(byPath[p], dir)
		}
	}
	for _, dirs := range byPath {
		slices.Sort(dirs)
	}
	for _, f := range files {
		if !packageFile(f.Path) {
			continue
		}
		from := path.Dir(f.Path)
		for _, p := range imports[f.Blob] {
			dirs := byPath[p]
			if len(dirs) == 0 {
				continue
			}
			// Two modules can have the same path; the importer means its own.
			to := dirs[0]
			if own := slices.IndexFunc(dirs, func(d string) bool { return rootOf[d] == rootOf[from] }); own >= 0 {
				to = dirs[own]
			}
			if to != from {
				t.imports[edge{from, to}] = true
			}
		}
		if len(t.imports) > maxImports {
			return tree{}, importLimit()
		}
	}
	return t, nil
}

func importLimit() error {
	return fmt.Errorf("the graph is limited to %d imports between the repository's Go packages, and there are more", maxImports)
}

// importPath returns the import path of dir and the directory of its module, the nearest one that roots has.
// Without a module dir stands in for the import path, and root is empty.
func importPath(roots map[string]string, dir string) (p, root string) {
	below := ""
	for root = dir; ; root = path.Dir(root) {
		if module, ok := roots[root]; ok {
			return path.Join(module, below), root
		}
		if root == "." {
			return dir, ""
		}
		below = path.Join(path.Base(root), below)
	}
}

func compare(base, head tree, changed changes) (Graph, error) {
	var g Graph
	add := func(dir, p string, c Change) {
		g.Packages = append(g.Packages, Package{Path: p, Dir: dir, Change: c, Files: changed.files[dir]})
	}
	for dir, p := range head.paths {
		_, before := base.paths[dir]
		switch {
		case !before:
			add(dir, p, Added)
		case changed.packages[dir]:
			add(dir, p, Changed)
		default:
			add(dir, p, Unchanged)
		}
	}
	for dir, p := range base.paths {
		if _, after := head.paths[dir]; !after {
			add(dir, p, Removed)
		}
	}
	if err := packageLimit(len(g.Packages)); err != nil {
		return Graph{}, err
	}
	slices.SortFunc(g.Packages, func(a, b Package) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Dir, b.Dir))
	})
	index := make(map[string]int, len(g.Packages))
	for i, p := range g.Packages {
		index[p.Dir] = i
	}
	for e := range head.imports {
		c := Added
		if base.imports[e] {
			c = Unchanged
		}
		g.Imports = append(g.Imports, Import{From: index[e.from], To: index[e.to], Change: c})
	}
	for e := range base.imports {
		if !head.imports[e] {
			g.Imports = append(g.Imports, Import{From: index[e.from], To: index[e.to], Change: Removed})
		}
	}
	if len(g.Imports) > maxImports {
		return Graph{}, importLimit()
	}
	slices.SortFunc(g.Imports, func(a, b Import) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	return g, nil
}
