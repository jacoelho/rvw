// Package interfaces compares the exported APIs of Go libraries in two snapshot trees.
package interfaces

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/mod/modfile"
	modpath "golang.org/x/mod/module"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/source"
)

// Extractor writes the snapshot's module roots to a private directory under TempDir.
type Extractor struct {
	TempDir string
}

// Candidates returns the directory keys used both for loading and for timeouts.
func (Extractor) Candidates(files []iface.File) []string {
	var dirs []string
	for _, f := range files {
		for _, p := range []string{f.OldPath, f.NewPath} {
			if goFile(p) && buildable(path.Dir(p)) {
				dirs = append(dirs, path.Dir(p))
			}
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

// buildable reports whether the go command can name dir as a package: it skips
// testdata and directories whose name starts with "_" or ".".
func buildable(dir string) bool {
	for e := range strings.SplitSeq(dir, "/") {
		if e == "testdata" || strings.HasPrefix(e, "_") || (strings.HasPrefix(e, ".") && e != ".") {
			return false
		}
	}
	return true
}

func goFile(p string) bool {
	return strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go")
}

type input struct {
	Old, New []module
	Dirs     []string
}

type module struct {
	Root       string
	Path       string
	Failure    string
	Dirs       []int
	OverBudget bool
}

const maxModuleBytes int64 = 16 << 20

// The worker expands one manifest path or diagnostic across all selected directories.
func (m module) expandedBytes(dirs []string) int64 {
	n := int64(len(m.Dirs) * (len(m.Path) + len(m.Failure)))
	if m.Path != "" {
		for _, i := range m.Dirs {
			if rel := relative(m.Root, dirs[i]); rel != "" {
				n += int64(1 + len(rel))
			}
		}
	}
	return n
}

// Extract submits comparisons in import-path order and removes both trees before returning.
func (x Extractor) Extract(ctx context.Context, req iface.Request) (out iface.Outcome, err error) {
	if len(req.Dirs) == 0 {
		return out, nil
	}
	return run(ctx, x.TempDir, req)
}

func prepareInput(ctx context.Context, tmp string, req iface.Request) (input, error) {
	old, err := write(ctx, req.Old, filepath.Join(tmp, string(source.SideOld)), req.Dirs, req.Limit)
	if err != nil {
		return input{}, fmt.Errorf("old side: %w", err)
	}
	nw, err := write(ctx, req.New, filepath.Join(tmp, string(source.SideNew)), req.Dirs, req.Limit)
	if err != nil {
		return input{}, fmt.Errorf("new side: %w", err)
	}
	return input{old, nw, req.Dirs}, nil
}

func write(ctx context.Context, tree iface.Tree, dir string, dirs []string, limit int64) ([]module, error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	roots := map[string][]int{}
	invalid := module{Failure: "Go package directory is not valid UTF-8"}
	missing := module{Failure: "no enclosing go.mod"}
	known := map[string]bool{}
	for i, d := range dirs {
		if !utf8.ValidString(d) {
			invalid.Dirs = append(invalid.Dirs, i)
			continue
		}
		root, ok, err := moduleRoot(ctx, tree, d, known)
		if err != nil {
			return nil, err
		}
		if !ok {
			files, listErr := tree.Files(ctx, d)
			if listErr != nil {
				return nil, listErr
			}
			if slices.ContainsFunc(files, goFile) {
				missing.Dirs = append(missing.Dirs, i)
			}
			continue
		}
		roots[root] = append(roots[root], i)
	}
	modules := make([]module, 0, len(roots)+2)
	for _, root := range slices.Sorted(maps.Keys(roots)) {
		modules = append(modules, module{Root: root, Dirs: roots[root]})
	}
	for _, m := range []module{invalid, missing} {
		if len(m.Dirs) != 0 {
			modules = append(modules, m)
		}
	}
	if err := materialize(ctx, tree, dir, dirs, modules, limit); err != nil {
		return nil, err
	}
	return modules, nil
}

func materialize(ctx context.Context, tree iface.Tree, dir string, dirs []string, modules []module, limit int64) error {
	writes := map[string]error{}
	sizes := map[string]int64{}
	var written int64
	copyRoot := func(root string) error {
		for existing, err := range writes {
			if within(root, existing) {
				return err
			}
		}
		for existing := range writes {
			if within(existing, root) {
				if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(existing))); err != nil {
					return fmt.Errorf("module files could not be replaced: %w", err)
				}
				written -= sizes[existing]
				delete(writes, existing)
				delete(sizes, existing)
			}
		}
		n, err := tree.Write(ctx, root, dir, limit-written)
		written += n
		sizes[root] = n
		if errors.Is(err, source.ErrTreeLimit) {
			err = fmt.Errorf("module files exceed %d bytes", limit)
		} else if err != nil {
			err = fmt.Errorf("module files could not be written: %w", err)
		}
		writes[root] = err
		return err
	}
	for i, m := range modules {
		if m.Failure != "" {
			continue
		}
		if err := copyRoot(m.Root); err != nil {
			modules[i].Failure = firstLine(err.Error())
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	for i, m := range modules {
		if m.Failure != "" {
			continue
		}
		path, err := prepareModule(ctx, dir, m.Root, copyRoot)
		modules[i].Path = path
		if err != nil {
			modules[i].Failure = firstLine(err.Error())
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	for i, m := range modules {
		for root, err := range writes {
			if m.Failure == "" && m.Root != root && within(m.Root, root) && err != nil {
				modules[i].Failure = firstLine(err.Error())
			}
		}
	}
	left := maxModuleBytes
	for i, m := range modules {
		if size := m.expandedBytes(dirs); size > left {
			m.Path, m.Failure, m.OverBudget = "", "", true
		} else {
			left -= size
			m.Path = strings.Clone(m.Path)
		}
		modules[i] = m
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

func checkManifest(name string) error {
	info, err := os.Stat(name) //nolint:gosec // both selected and replacement manifests are local paths in symlink-free snapshot trees
	if err != nil {
		return err
	}
	// Bound manifest parsing by the Go module archive limit for go.mod.
	if info.Size() > 16<<20 {
		return errors.New("go.mod exceeds 16 MiB")
	}
	return nil
}

func prepareModule(ctx context.Context, dir, root string, copyRoot func(string) error) (string, error) {
	name := filepath.Join(dir, root, "go.mod")
	if err := checkManifest(name); err != nil {
		return "", err
	}
	b, err := os.ReadFile(name) //nolint:gosec // validated snapshot path containing only regular files
	if err != nil {
		return "", err
	}
	m, err := modfile.Parse(name, b, nil)
	if err != nil {
		return "", err
	}
	if m.Module == nil || m.Module.Mod.Path == "" {
		return "", errors.New("go.mod: missing module path")
	}
	if err := modpath.CheckImportPath(m.Module.Mod.Path); err != nil {
		return "", fmt.Errorf("go.mod: %w", err)
	}
	return m.Module.Mod.Path, copyReplacements(ctx, dir, root, m.Replace, copyRoot)
}

func copyReplacements(ctx context.Context, dir, root string, replacements []*modfile.Replace, copyRoot func(string) error) error {
	for _, r := range replacements {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.New.Version != "" {
			continue
		}
		p := r.New.Path
		target := filepath.Join(root, p)
		if filepath.IsAbs(p) || !filepath.IsLocal(target) {
			return fmt.Errorf("go.mod: replacement %q escapes the materialised side", p)
		}
		if target == "." {
			target = ""
		}
		if err := copyRoot(target); err != nil {
			return fmt.Errorf("go.mod: replacement %q: %w", p, err)
		}
		if err := checkManifest(filepath.Join(dir, target, "go.mod")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("go.mod: replacement %q: %w", p, err)
		}
	}
	return nil
}

// within reports whether directory d is r or below it; "" is the tree's root.
func within(d, r string) bool { return r == "" || d == r || strings.HasPrefix(d, r+"/") }

// moduleRoot returns the nearest directory at or above d holding a go.mod on tree.
func moduleRoot(ctx context.Context, tree iface.Tree, d string, known map[string]bool) (string, bool, error) {
	for {
		dir := d
		if dir == "." {
			dir = ""
		}
		has, seen := known[dir]
		if !seen {
			var err error
			if has, err = tree.Exists(ctx, path.Join(dir, "go.mod")); err != nil {
				return "", false, err
			}
			known[dir] = has
		}
		if has {
			return dir, true, nil
		}
		if dir == "" {
			return "", false, nil
		}
		d = path.Dir(dir)
	}
}
