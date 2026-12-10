// Package interfaces derives the interface changes of Go code (REQ-API-001 to REQ-API-006): it
// writes the module roots holding the changed packages of each side into a private temporary
// directory, type-checks those packages with the local go toolchain, offline, and compares their
// exported API with Go's compatibility rules (golang.org/x/exp/apidiff).
package interfaces

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/exp/apidiff"
	"golang.org/x/tools/go/packages"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/source"
)

// toolchainEnv is REQ-API-003's environment: no download, no other toolchain, no workspace file,
// no cgo. Later entries override the inherited ones.
var toolchainEnv = []string{"GOPROXY=off", "GOTOOLCHAIN=local", "GOFLAGS=-mod=readonly", "GOWORK=off", "CGO_ENABLED=0"}

// Extractor derives Go interface changes. TempDir is where each derivation's private directory is
// made; "" is the system's temporary directory.
type Extractor struct {
	TempDir string
}

// Language returns language.Go.
func (Extractor) Language() language.ID { return language.Go }

// Packages returns the directory of every old and new path of files, as Go names a package by its
// directory: a directory of test files alone, of a main package, or of a file renamed out of Go
// included.
func (Extractor) Packages(files []iface.File) []string {
	var out []string
	for _, f := range files {
		for _, p := range []string{f.OldPath, f.NewPath} {
			if p != "" {
				out = append(out, path.Dir(p))
			}
		}
	}
	return out
}

// side is one side of a derivation: its tree, where it is written, and its loaded packages.
type side struct {
	tree  iface.Tree
	roots map[string]string // package directory → module root directory, "" for the tree root
	pkgs  map[string]*packages.Package
	dirOf map[string]string // import path → package directory
	dir   string
}

// Extract derives the interface changes of req's changed Go packages, and names those it cannot
// derive with why. An error is a failure to read the trees or a cancelled ctx. The private
// directory is removed before it returns.
func (x Extractor) Extract(ctx context.Context, req iface.Request) (_ []iface.Extracted, _ []iface.NotDerived, err error) {
	dirs := packageDirs(req.Files)
	if len(dirs) == 0 {
		return nil, nil, nil
	}
	tmp, err := os.MkdirTemp(x.TempDir, "rvw-interfaces-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	failed := map[string]string{} // package directory → reason
	sides := [2]*side{{tree: req.Old, dir: filepath.Join(tmp, "old")}, {tree: req.New, dir: filepath.Join(tmp, "new")}}
	_, lookErr := exec.LookPath("go")
	for _, s := range sides {
		if err := x.write(ctx, s, dirs, req.Limit, failed); err != nil {
			return nil, nil, err
		}
		if lookErr != nil {
			s.noGo(dirs, failed)
			continue
		}
		if err := s.load(ctx, dirs, failed); err != nil {
			return nil, nil, err
		}
	}
	return compare(sides[0], sides[1], failed)
}

// packageDirs returns the directories of the changed .go files that are not test files.
func packageDirs(files []iface.File) []string {
	var dirs []string
	for _, f := range files {
		for _, p := range []string{f.OldPath, f.NewPath} {
			if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
				dirs = append(dirs, path.Dir(p))
			}
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

// write finds each package directory's module root on s and writes the outermost roots into s.dir.
func (x Extractor) write(ctx context.Context, s *side, dirs []string, limit int64, failed map[string]string) error {
	s.roots = map[string]string{}
	known := map[string]bool{}
	for _, d := range dirs {
		root, ok, err := moduleRoot(ctx, s.tree, d, known)
		if err != nil {
			return err
		}
		if ok {
			s.roots[d] = root
		}
	}
	roots := slices.Sorted(func(yield func(string) bool) {
		for _, r := range s.roots {
			if !yield(r) {
				return
			}
		}
	})
	roots = slices.Compact(roots)
	var written int64
	var outer []string
	for _, r := range roots {
		if slices.ContainsFunc(outer, func(o string) bool { return within(r, o) }) {
			continue
		}
		outer = append(outer, r)
		n, err := s.tree.Write(ctx, r, s.dir, limit-written)
		written += n
		if errors.Is(err, source.ErrTreeLimit) {
			for d, root := range s.roots {
				if within(root, r) {
					failed[d] = fmt.Sprintf("its module's files exceed %d bytes", limit)
					delete(s.roots, d)
				}
			}
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			for d, root := range s.roots {
				if within(root, r) {
					failed[d] = fmt.Sprintf("its module's files could not be written: %v", err)
					delete(s.roots, d)
				}
			}
			continue
		}
	}
	return os.MkdirAll(s.dir, 0o700)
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

// loadMode is what the comparison needs: types for apidiff, syntax for declaration lines.
// Dependencies are read from export data, not type-checked from source.
const loadMode = packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo | packages.NeedFiles

// load type-checks the package directories present on s, one go list per module root.
func (s *side) load(ctx context.Context, dirs []string, failed map[string]string) error {
	s.pkgs, s.dirOf = map[string]*packages.Package{}, map[string]string{}
	byRoot := map[string][]string{}
	for _, d := range dirs {
		root, ok := s.roots[d]
		if !ok || !isLibrary(filepath.Join(s.dir, filepath.FromSlash(d))) {
			continue
		}
		byRoot[root] = append(byRoot[root], d)
	}
	for _, root := range slices.Sorted(func(yield func(string) bool) {
		for r := range byRoot {
			if !yield(r) {
				return
			}
		}
	}) {
		patterns := make([]string, len(byRoot[root]))
		for k, d := range byRoot[root] {
			patterns[k] = pattern(root, d)
		}
		cfg := &packages.Config{
			Context: ctx,
			Mode:    loadMode,
			Dir:     filepath.Join(s.dir, filepath.FromSlash(root)),
			Env:     append(os.Environ(), toolchainEnv...),
		}
		pkgs, err := packages.Load(cfg, patterns...)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			for _, d := range byRoot[root] {
				failed[d] = firstLine(err.Error())
			}
			continue
		}
		for _, p := range pkgs {
			if p.Name == "main" {
				continue
			}
			d, err := s.relDir(p)
			if err != nil {
				return err
			}
			s.dirOf[p.PkgPath] = d
			if len(p.Errors) > 0 {
				failed[d] = loadError(p.Errors[0])
				continue
			}
			s.pkgs[p.PkgPath] = p
		}
	}
	return nil
}

// pattern is the go list pattern of package directory d in the module at root.
func pattern(root, d string) string {
	rel := d
	if root != "" {
		rel = strings.TrimPrefix(strings.TrimPrefix(d, root), "/")
	}
	if rel == "" || rel == "." {
		return "."
	}
	return "./" + rel
}

// relDir is p's directory from the tree's root, slash-separated. go list reports the directory
// of every package a directory pattern matches, so p.Dir lies within s.dir.
func (s *side) relDir(p *packages.Package) (string, error) {
	rel, err := filepath.Rel(s.dir, p.Dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("go list placed package %s at %q, outside %s", p.PkgPath, p.Dir, s.dir)
	}
	return filepath.ToSlash(rel), nil
}

// noGo names each library package directory of s as not derived because there is no go command.
func (s *side) noGo(dirs []string, failed map[string]string) {
	for _, d := range dirs {
		if _, ok := s.roots[d]; ok && isLibrary(filepath.Join(s.dir, filepath.FromSlash(d))) {
			failed[d] = "the go command is not on PATH"
		}
	}
}

// isLibrary reports whether dir holds a non-test .go file whose package clause is not main.
func isLibrary(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.PackageClauseOnly)
		if err == nil && f.Name.Name != "main" {
			return true
		}
	}
	return false
}

func firstLine(s string) string {
	return strings.SplitN(s, "\n", 2)[0]
}

// loadError is the first line of e that names the problem: the toolchain heads a compile error
// with a "# package" line.
func loadError(e packages.Error) string {
	for line := range strings.Lines(e.Msg) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			if e.Pos != "" && e.Pos != "-" {
				return e.Pos + ": " + line
			}
			return line
		}
	}
	return e.Error()
}

// compare lists each package's changes, or why it is not derived. A package whose directory on
// either side failed is not derived on either.
func compare(old, nw *side, failed map[string]string) ([]iface.Extracted, []iface.NotDerived, error) {
	paths := map[string]bool{}
	for p := range old.pkgs {
		paths[p] = true
	}
	for p := range nw.pkgs {
		paths[p] = true
	}
	var out []iface.Extracted
	for _, p := range slices.Sorted(func(yield func(string) bool) {
		for k := range paths {
			if !yield(k) {
				return
			}
		}
	}) {
		if failedOn(old, p, failed) || failedOn(nw, p, failed) {
			continue
		}
		o, n := old.pkgs[p], nw.pkgs[p]
		report := apidiff.Changes(typesOf(o, n), typesOf(n, o))
		out = append(out, group(p, report, o, n, old.dir, nw.dir)...)
	}
	var not []iface.NotDerived
	for _, k := range slices.Sorted(func(yield func(string) bool) {
		for k := range failed {
			if !yield(k) {
				return
			}
		}
	}) {
		not = append(not, iface.NotDerived{Package: k, Reason: failed[k]})
	}
	return out, not, nil
}

// failedOn reports whether import path p's directory on s failed.
func failedOn(s *side, p string, failed map[string]string) bool {
	d, ok := s.dirOf[p]
	if !ok {
		return false
	}
	_, bad := failed[d]
	return bad
}

// typesOf is p's types, or an empty package standing in for a package absent on p's side.
func typesOf(p, other *packages.Package) *types.Package {
	if p != nil {
		return p.Types
	}
	return types.NewPackage(other.PkgPath, other.Name)
}

// group gathers a package's report into one change per object the report names.
func group(pkgPath string, report apidiff.Report, old, nw *packages.Package, oldDir, newDir string) []iface.Extracted {
	type acc struct {
		messages []string
		breaking bool
	}
	byName := map[string]*acc{}
	var order []string
	for _, c := range report.Changes {
		name, msg := splitMessage(c.Message)
		a := byName[name]
		if a == nil {
			a = &acc{}
			byName[name] = a
			order = append(order, name)
		}
		a.messages = append(a.messages, msg)
		a.breaking = a.breaking || !c.Compatible
	}
	out := make([]iface.Extracted, 0, len(order))
	for _, name := range order {
		a := byName[name]
		base, member := subject(name)
		if hosts := hostsOf(old, nw, base); len(hosts) > 0 {
			for _, h := range hosts {
				e := iface.Extracted{Package: pkgPath, Name: h, Impact: iface.ImpactAdditive}
				for _, m := range a.messages {
					e.Messages = append(e.Messages, name+": "+m)
				}
				if a.breaking {
					e.Impact = iface.ImpactBreaking
				}
				oldObj, newObj := lookup(old, h, ""), lookup(nw, h, "")
				e.Old, e.New = site(old, oldObj, oldDir), site(nw, newObj, newDir)
				e.Status = iface.StatusOf(oldObj != nil, newObj != nil)
				out = append(out, e)
			}
			continue
		}
		e := iface.Extracted{Package: pkgPath, Name: name, Messages: a.messages, Impact: iface.ImpactAdditive}
		if a.breaking {
			e.Impact = iface.ImpactBreaking
		}
		oldObj, newObj := lookup(old, base, member), lookup(nw, base, member)
		e.Old, e.New = site(old, oldObj, oldDir), site(nw, newObj, newDir)
		e.Status = iface.StatusOf(oldObj != nil, newObj != nil)
		if oldObj == nil && newObj == nil {
			e.Status = iface.Modified
		}
		out = append(out, e)
	}
	return out
}

// hostsOf names the exported types of either side that embed the unexported type base, directly
// or through other embedded types of the package: a change apidiff reports on base reaches callers
// through them.
func hostsOf(old, nw *packages.Package, base string) []string {
	if base == "" || token.IsExported(base) {
		return nil
	}
	var hosts []string
	for _, p := range []*packages.Package{old, nw} {
		if p == nil {
			continue
		}
		scope := p.Types.Scope()
		for _, n := range scope.Names() {
			obj, ok := scope.Lookup(n).(*types.TypeName)
			if ok && obj.Exported() && embeds(obj.Type(), base, p.Types, map[*types.Named]bool{}) {
				hosts = append(hosts, n)
			}
		}
	}
	slices.Sort(hosts)
	return slices.Compact(hosts)
}

// embeds reports whether t's struct embeds pkg's type base, directly or through pkg's embedded types.
func embeds(t types.Type, base string, pkg *types.Package, seen map[*types.Named]bool) bool {
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for f := range st.Fields() {
		if !f.Embedded() {
			continue
		}
		ft := types.Unalias(f.Type())
		if ptr, ok := ft.(*types.Pointer); ok {
			ft = types.Unalias(ptr.Elem())
		}
		named, ok := ft.(*types.Named)
		if !ok || named.Obj().Pkg() != pkg || seen[named] {
			continue
		}
		seen[named] = true
		if named.Obj().Name() == base || embeds(named, base, pkg, seen) {
			return true
		}
	}
	return false
}

// splitMessage splits an apidiff message into the object it names and what changed. A change to
// another object's method set ("embedded.M, method set of *T: removed") belongs to that object.
func splitMessage(m string) (name, msg string) {
	name, msg, ok := strings.Cut(m, ": ")
	if !ok {
		return m, ""
	}
	if before, set, found := strings.Cut(name, ", method set of "); found {
		return strings.TrimPrefix(set, "*"), before + ": " + msg
	}
	return name, msg
}

// subject parses an object name as apidiff writes it ("F", "T", "T.F", "(*T).M", "G[T].M") into
// the package-level name and its field or method. A name in another package ("./sub.T",
// "example.com/p.T") has no base.
func subject(name string) (base, member string) {
	if strings.HasPrefix(name, "./") || strings.Contains(name, "/") {
		return "", ""
	}
	s := strings.TrimPrefix(name, "(")
	s = strings.TrimPrefix(s, "*")
	end := strings.IndexAny(s, ".)[")
	if end < 0 {
		return s, ""
	}
	base, rest := s[:end], s[end:]
	if rest[0] == '[' {
		if k := strings.Index(rest, "]"); k >= 0 {
			rest = rest[k+1:]
		}
	}
	rest = strings.TrimPrefix(rest, ")")
	rest = strings.TrimPrefix(rest, ".")
	if k := strings.IndexAny(rest, ".,"); k >= 0 {
		rest = rest[:k]
	}
	return base, rest
}

// lookup finds base, and its field or method member, among p's declarations.
func lookup(p *packages.Package, base, member string) types.Object {
	if p == nil || base == "" {
		return nil
	}
	obj := p.Types.Scope().Lookup(base)
	if obj == nil || member == "" {
		return obj
	}
	if _, ok := obj.(*types.TypeName); !ok {
		return nil
	}
	sel, index, _ := types.LookupFieldOrMethod(obj.Type(), true, p.Types, member)
	if sel == nil || len(index) == 0 || sel.Pkg() != p.Types {
		return nil
	}
	return sel
}

// site is the lines of obj's declaration in p, from the tree's root; nil when obj is nil or its
// declaration is not in p's files.
func site(p *packages.Package, obj types.Object, dir string) *iface.Site {
	if p == nil || obj == nil || !obj.Pos().IsValid() {
		return nil
	}
	for _, f := range p.Syntax {
		if f.FileStart > obj.Pos() || obj.Pos() >= f.FileEnd {
			continue
		}
		start, end := declSpan(f, obj.Pos())
		// The file's own lines, not those a //line directive names: the site is quoted from the tree.
		from, to := p.Fset.PositionFor(start, false), p.Fset.PositionFor(end, false)
		rel, err := filepath.Rel(dir, from.Filename)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil
		}
		return &iface.Site{Path: filepath.ToSlash(rel), Lines: source.LineRange{Start: from.Line, End: max(to.Line, from.Line)}}
	}
	return nil
}

// declSpan is the extent of the declaration whose name is at pos: a function's signature without
// its body, a field or method line, or a type, var or const spec, with its keyword when it is
// the only spec of its declaration.
func declSpan(f *ast.File, pos token.Pos) (token.Pos, token.Pos) {
	start, end := pos, pos
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if n.Pos() > pos || n.End() <= pos {
			return false
		}
		stack = append(stack, n)
		if id, ok := n.(*ast.Ident); ok && id.Pos() == pos {
			start, end = spanOf(stack)
			return false
		}
		return true
	})
	return start, end
}

func spanOf(stack []ast.Node) (token.Pos, token.Pos) {
	for k, node := range slices.Backward(stack) {
		switch n := node.(type) {
		case *ast.FuncDecl:
			return n.Pos(), n.Type.End()
		case *ast.Field:
			return n.Pos(), n.End()
		case *ast.TypeSpec, *ast.ValueSpec:
			if g, ok := stack[k-1].(*ast.GenDecl); ok && k > 0 && len(g.Specs) == 1 && !g.Lparen.IsValid() {
				return g.Pos(), g.End()
			}
			return n.Pos(), n.End()
		}
	}
	return stack[len(stack)-1].Pos(), stack[len(stack)-1].End()
}
