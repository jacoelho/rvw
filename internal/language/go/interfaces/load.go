package interfaces

import (
	"context"
	"errors"
	"fmt"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	modpath "golang.org/x/mod/module"
	"golang.org/x/tools/go/packages"
)

type state uint8

const (
	absent state = iota
	command
	unchecked
	needsLoad
	library
)

type result struct {
	pkg      *packages.Package
	identity string
	reason   string
	state    state
}

func failed(reason string) result {
	return result{state: unchecked, reason: reason}
}

func buildScope(ctx context.Context) (string, error) {
	if _, err := exec.LookPath("go"); err != nil {
		return "", errors.New("the go command is not on PATH")
	}
	out, err := exec.CommandContext(ctx, "go", "env", "GOVERSION", "GOOS", "GOARCH").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("go env: %w: %s", err, firstLine(string(out)))
	}
	env := strings.Fields(string(out))
	if len(env) != 3 {
		return "", errors.New("go env did not report toolchain, GOOS and GOARCH")
	}
	return fmt.Sprintf("%s · %s/%s · cgo off · workspace off", env[0], env[1], env[2]), nil
}

func load(ctx context.Context, side string, dirs []string, modules []module, toolErr error) map[string]result {
	results := make(map[string]result)
	for _, m := range modules {
		var selected []string
		for _, i := range m.Dirs {
			d := dirs[i]
			r := m.candidate(side, d, toolErr)
			if r.state == needsLoad {
				selected = append(selected, d)
			} else {
				results[d] = r
			}
		}
		if len(selected) != 0 {
			if err := loadModule(ctx, side, m, selected, results); err != nil {
				r := failed(firstLine(err.Error()))
				for _, d := range selected {
					results[d] = r
				}
			}
		}
		for _, i := range m.Dirs {
			d := dirs[i]
			if r := results[d]; r.state == unchecked && m.Path != "" {
				r.identity = m.importPath(d)
				results[d] = r
			}
		}
	}
	rejectDuplicates(results)
	return results
}

func (m module) candidate(side, d string, toolErr error) result {
	if m.OverBudget {
		return failed("expanded module paths and diagnostics exceed the 16 MiB per-side limit")
	}
	if m.Failure != "" {
		return failed(m.Failure)
	}
	r := inspect(filepath.Join(side, d), toolErr)
	if r.state != needsLoad {
		return r
	}
	if strings.Contains(d, "...") {
		return failed("directory cannot be used as a literal Go package pattern")
	}
	if err := modpath.CheckImportPath(m.importPath(d)); err != nil {
		return failed(err.Error())
	}
	return r
}

func (m module) importPath(dir string) string {
	return path.Join(m.Path, pattern(m.Root, dir))
}

func inspect(dir string, toolErr error) result {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return result{state: absent}
	}
	if err != nil {
		return failed(err.Error())
	}
	fset := token.NewFileSet()
	kind, excluded := absent, false
	for _, e := range entries {
		if e.IsDir() || !goFile(e.Name()) {
			continue
		}
		if toolErr == nil {
			return result{state: needsLoad}
		}
		// Only infer a command from source when go list itself is unavailable.
		ok, err := build.Default.MatchFile(dir, e.Name())
		if err != nil {
			return failed(err.Error())
		}
		if !ok {
			excluded = true
			continue
		}
		f, parseErr := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.PackageClauseOnly)
		if parseErr != nil {
			return failed(firstLine(parseErr.Error()))
		}
		if f.Name.Name != "main" {
			return failed(toolErr.Error())
		}
		kind = command
	}
	if kind == absent && excluded {
		return failed(toolErr.Error())
	}
	return result{state: kind}
}

const loadMode = packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo | packages.NeedFiles

func loadModule(ctx context.Context, side string, mod module, dirs []string, results map[string]result) error {
	patterns := make([]string, len(dirs))
	for k, d := range dirs {
		patterns[k] = pattern(mod.Root, d)
	}
	cfg := &packages.Config{Context: ctx, Mode: loadMode, Dir: filepath.Join(side, mod.Root)}
	if vendor, err := os.Stat(filepath.Join(cfg.Dir, "vendor")); err == nil && vendor.IsDir() {
		// Let go list select vendor or readonly by module version and vendor metadata.
		cfg.Env = append(os.Environ(), "GOFLAGS=-buildvcs=false")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return err
	}
	return assignPackages(side, mod, dirs, pkgs, results)
}

func assignPackages(side string, mod module, dirs []string, pkgs []*packages.Package, results map[string]result) error {
	wanted := make(map[string]bool)
	byPath := make(map[string]string)
	for _, d := range dirs {
		wanted[d] = true
		byPath[mod.importPath(d)] = d
	}
	missing := "go list did not identify a package in this directory"
	for _, p := range pkgs {
		d, relErr := filepath.Rel(side, p.Dir)
		if relErr != nil || !wanted[d] {
			if len(p.Errors) == 0 {
				return fmt.Errorf("unexpected package %q at %q", p.PkgPath, p.Dir)
			}
			d = byPath[p.ID]
			if d == "" {
				missing = "go list returned an unlocated error: " + loadError(p.Errors[0])
				continue
			}
		}
		if _, seen := results[d]; seen {
			results[d] = failed("multiple packages reported for this directory")
		} else {
			results[d] = classify(p)
		}
	}
	for _, d := range dirs {
		if _, seen := results[d]; !seen {
			results[d] = failed(missing)
		}
	}
	return nil
}

func classify(p *packages.Package) result {
	switch {
	case confirmedCommand(p):
		return result{state: command}
	case len(p.Errors) > 0:
		return failed(loadError(p.Errors[0]))
	case p.Name == "" || p.PkgPath == "" || p.Types == nil || p.IllTyped || len(p.Syntax) == 0:
		return failed("Go did not return a complete typed library")
	default:
		return result{state: library, pkg: p, identity: p.PkgPath}
	}
}

func confirmedCommand(p *packages.Package) bool {
	if p.Name != "main" || len(p.Syntax) == 0 || len(p.Syntax) != len(p.GoFiles) {
		return false
	}
	for _, f := range p.Syntax {
		if f.Name.Name != p.Name {
			return false
		}
	}
	return true
}

func rejectDuplicates(results map[string]result) {
	byPath := map[string][]string{}
	for d, r := range results {
		if r.identity != "" {
			byPath[r.identity] = append(byPath[r.identity], d)
		}
	}
	for pkg, dirs := range byPath {
		if len(dirs) > 1 {
			for _, d := range dirs {
				results[d] = result{state: unchecked, reason: "duplicate import path " + pkg, identity: pkg}
			}
		}
	}
}

// pattern is the go list pattern of package directory d in the module at root.
func pattern(root, d string) string {
	if rel := relative(root, d); rel != "" {
		return "./" + rel
	}
	return "."
}

func relative(root, d string) string {
	rel := d
	if root != "" {
		rel = strings.TrimPrefix(strings.TrimPrefix(d, root), "/")
	}
	if rel == "." {
		return ""
	}
	return rel
}

func firstLine(s string) string {
	for line := range strings.Lines(s) {
		if line = strings.TrimSpace(line); line != "" {
			return strings.Clone(line)
		}
	}
	return "Go toolchain returned no diagnostic text"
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
	return firstLine(e.Msg)
}
