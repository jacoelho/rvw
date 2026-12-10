package interfaces_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language/go/interfaces"
	"github.com/jacoelho/rvw/internal/source"
)

// memTree is a tree held in memory: path → contents.
type memTree map[string]string

func (m memTree) Exists(_ context.Context, p string) (bool, error) {
	_, ok := m[p]
	return ok, nil
}

func (m memTree) Write(_ context.Context, root, dir string, limit int64) (int64, error) {
	var n int64
	for p, body := range m {
		if root != "" && p != root && !strings.HasPrefix(p, root+"/") {
			continue
		}
		n += int64(len(body))
		if n > limit {
			return 0, source.ErrTreeLimit
		}
		to := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return 0, err
		}
		if err := os.WriteFile(to, []byte(body), 0o600); err != nil {
			return 0, err
		}
	}
	return n, nil
}

func changed(old, nw memTree) []iface.File {
	var files []iface.File
	for p, body := range old {
		if nb, ok := nw[p]; !ok {
			files = append(files, iface.File{OldPath: p})
		} else if nb != body {
			files = append(files, iface.File{OldPath: p, NewPath: p})
		}
	}
	for p := range nw {
		if _, ok := old[p]; !ok {
			files = append(files, iface.File{NewPath: p})
		}
	}
	return files
}

const goMod = "module example.com/m\n\ngo 1.22\n"

type row struct {
	Name     string
	Status   iface.Status
	Impact   iface.Impact
	Old, New string
}

func rows(es []iface.Extracted) []row {
	site := func(s *iface.Site) string {
		if s == nil {
			return ""
		}
		return path.Base(s.Path) + ":" + itoa(s.Lines.Start) + "-" + itoa(s.Lines.End)
	}
	out := make([]row, len(es))
	for k, e := range es {
		out[k] = row{Name: e.Name, Status: e.Status, Impact: e.Impact, Old: site(e.Old), New: site(e.New)}
	}
	return out
}

func itoa(n int) string { return fmt.Sprintf("%02d", n) }

func needGo(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go is not on PATH")
	}
}

// TestExtractGo covers REQ-API-001 to REQ-API-004 and REQ-API-006.
func TestExtractGo(t *testing.T) {
	needGo(t)
	old := memTree{
		"go.mod":        goMod,
		"a/a.go":        "package a\n\nfunc F(x int) {}\n\ntype T struct{}\n\nfunc (T) M() {}\n\nfunc Body() int { return 1 }\n",
		"a/base.go":     "package a\n\ntype base struct{}\n\nfunc (base) Extra() {}\n",
		"a/emb.go":      "package a\n\ntype Emb struct{ base }\n",
		"a/more.go":     "package a\n\ntype more struct{}\n",
		"a/emb2.go":     "package a\n\ntype Emb2 struct{ *more }\n",
		"a/a_test.go":   "package a\n\nfunc TestHelper(int) {}\n",
		"b/b.go":        "package b\n\nfunc G() {}\n",
		"cmd/x/main.go": "package main\n\nfunc Exported() {}\n\nfunc main() {}\n",
	}
	nw := memTree{
		"go.mod":        goMod,
		"a/a.go":        "package a\n\nfunc F(x, y int) {}\n\ntype T struct{}\n\nfunc Body() int { return 2 }\n\ntype N struct {\n\tA int\n\tB int\n}\n",
		"a/base.go":     "package a\n\ntype base struct{}\n",
		"a/emb.go":      "package a\n\ntype Emb struct{ base }\n",
		"a/more.go":     "package a\n\ntype more struct{}\n\nfunc (more) Added() {}\n",
		"a/emb2.go":     "package a\n\ntype Emb2 struct{ *more }\n",
		"a/a_test.go":   "package a\n\nfunc TestHelper(string) {}\n",
		"b/b.go":        "package b\n\nfunc G() { undefined() }\n",
		"cmd/x/main.go": "package main\n\nfunc Exported(int) {}\n\nfunc main() {}\n",
	}
	got, not, err := interfaces.Extractor{}.Extract(t.Context(), iface.Request{Old: old, New: nw, Files: changed(old, nw), Limit: iface.MaxTreeBytes})
	if err != nil {
		t.Fatal(err)
	}
	want := []row{
		{Name: "Emb", Status: iface.Modified, Impact: iface.ImpactBreaking, Old: "emb.go:03-03", New: "emb.go:03-03"},
		{Name: "Emb2", Status: iface.Modified, Impact: iface.ImpactAdditive, Old: "emb2.go:03-03", New: "emb2.go:03-03"},
		{Name: "F", Status: iface.Modified, Impact: iface.ImpactBreaking, Old: "a.go:03-03", New: "a.go:03-03"},
		{Name: "N", Status: iface.Added, Impact: iface.ImpactAdditive, New: "a.go:09-12"},
		{Name: "T.M", Status: iface.Removed, Impact: iface.ImpactBreaking, Old: "a.go:07-07"},
	}
	g := rows(got)
	slices.SortFunc(g, func(a, b row) int { return strings.Compare(a.Name, b.Name) })
	if !reflect.DeepEqual(g, want) {
		t.Errorf("changes =\n%+v\nwant\n%+v", g, want)
	}
	if len(not) != 1 || not[0].Package != "b" || !strings.Contains(not[0].Reason, "b.go:3") || !strings.Contains(not[0].Reason, "undefined") {
		t.Errorf("not derived = %+v; want b with its type error", not)
	}
}

func extract(t *testing.T, x interfaces.Extractor, limit int64, old, nw memTree) ([]iface.Extracted, []iface.NotDerived) {
	t.Helper()
	got, not, err := x.Extract(t.Context(), iface.Request{Old: old, New: nw, Files: changed(old, nw), Limit: limit})
	if err != nil {
		t.Fatal(err)
	}
	return got, not
}

func pair(mod string) (memTree, memTree) {
	imports := ""
	if strings.Contains(mod, "require ") {
		imports = "import _ \"example.invalid/dep\"\n\n"
	}
	return memTree{"go.mod": mod, "p/p.go": "package p\n\n" + imports + "func F() {}\n"},
		memTree{"go.mod": mod, "p/p.go": "package p\n\n" + imports + "func F(int) {}\n"}
}

// TestExtractGoNotDerived covers REQ-API-003, REQ-API-005 and REQ-API-006: what the offline
// toolchain cannot load, and what exceeds the limit, is named with why and nothing else.
func TestExtractGoNotDerived(t *testing.T) {
	needGo(t)
	cases := map[string]struct {
		mod    string
		limit  int64
		path   string
		reason string
	}{
		"newer go line":     {mod: "module example.com/m\n\ngo 1.999\n", limit: iface.MaxTreeBytes, reason: "1.999"},
		"module not cached": {mod: "module example.com/m\n\ngo 1.22\n\nrequire example.invalid/dep v1.0.0\n", limit: iface.MaxTreeBytes, reason: "example.invalid/dep"},
		"over the limit":    {mod: goMod, limit: 10, reason: "exceed 10 bytes"},
		"no go on PATH":     {mod: goMod, limit: iface.MaxTreeBytes, path: t.TempDir(), reason: "the go command is not on PATH"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if tc.path != "" {
				t.Setenv("PATH", tc.path)
			}
			old, nw := pair(tc.mod)
			got, not := extract(t, interfaces.Extractor{TempDir: t.TempDir()}, tc.limit, old, nw)
			if len(got) != 0 {
				t.Errorf("changes = %+v; want none", got)
			}
			if len(not) != 1 || !strings.Contains(not[0].Reason, tc.reason) {
				t.Errorf("not derived = %+v; want one naming %q", not, tc.reason)
			}
		})
	}
}

// TestExtractGoOneSideNotDerived covers REQ-API-006: a package whose old side exceeds the limit is
// derived for neither side, so its new side's declarations are not listed as added.
func TestExtractGoOneSideNotDerived(t *testing.T) {
	needGo(t)
	old := memTree{"go.mod": goMod, "p/p.go": "package p\n\nfunc F() {}\n\n// " + strings.Repeat("x", 200) + "\n"}
	nw := memTree{"go.mod": goMod, "p/p.go": "package p\n\nfunc F(int) {}\n"}
	got, not := extract(t, interfaces.Extractor{}, 100, old, nw)
	if len(got) != 0 {
		t.Errorf("changes = %+v; want none", rows(got))
	}
	if len(not) != 1 || not[0].Package != "p" || !strings.Contains(not[0].Reason, "exceed 100 bytes") {
		t.Errorf("not derived = %+v; want p over the limit", not)
	}
}

// TestExtractGoIsolated covers REQ-API-003: a toolchain line, a go.work naming a missing module
// and a cgo file neither stop the offline load nor fetch anything.
func TestExtractGoIsolated(t *testing.T) {
	needGo(t)
	mod := "module example.com/m\n\ngo 1.22\n\ntoolchain go1.999.0\n"
	work := "go 1.22\n\nuse (\n\t.\n\t./missing\n)\n"
	cgo := "package p\n\n// #include <stdio.h>\nimport \"C\"\n\nfunc C1() {}\n"
	old := memTree{"go.mod": mod, "go.work": work, "p/cgo.go": cgo, "p/p.go": "package p\n\nfunc F() {}\n"}
	nw := memTree{"go.mod": mod, "go.work": work, "p/cgo.go": cgo, "p/p.go": "package p\n\nfunc F(int) {}\n"}
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(not) != 0 || len(got) != 1 || got[0].Name != "F" {
		t.Errorf("changes = %+v, not derived = %+v; want F alone", got, not)
	}
}

// TestExtractGoLeavesNothing covers REQ-API-002: the private directory is gone when Extract
// returns.
func TestExtractGoLeavesNothing(t *testing.T) {
	needGo(t)
	dir := t.TempDir()
	old, nw := pair(goMod)
	if got, _ := extract(t, interfaces.Extractor{TempDir: dir}, iface.MaxTreeBytes, old, nw); len(got) != 1 {
		t.Fatalf("changes = %+v; want F", got)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("temporary directory holds %v (%v); want nothing", entries, err)
	}
}

// TestExtractGoNestedModule covers REQ-API-002: a package compares within its nearest module.
func TestExtractGoNestedModule(t *testing.T) {
	needGo(t)
	old := memTree{"go.mod": goMod, "sub/go.mod": "module example.com/sub\n\ngo 1.22\n", "sub/q/q.go": "package q\n\nvar V int\n"}
	nw := memTree{"go.mod": goMod, "sub/go.mod": "module example.com/sub\n\ngo 1.22\n", "sub/q/q.go": "package q\n\nvar V string\n"}
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(not) != 0 || len(got) != 1 || got[0].Package != "example.com/sub/q" || got[0].Name != "V" || got[0].New.Path != "sub/q/q.go" {
		t.Errorf("changes = %+v, not derived = %+v; want V of example.com/sub/q in sub/q/q.go", got, not)
	}
}

// TestPackages covers REQ-API-005's timeout report: Go names a package by its directory, and every
// old and new path counts, test files, main packages and files renamed out of Go included.
func TestPackages(t *testing.T) {
	t.Parallel()
	got := interfaces.Extractor{}.Packages([]iface.File{
		{OldPath: "a.go", NewPath: "a.go"},
		{OldPath: "p/p_test.go", NewPath: "p/p_test.go"},
		{OldPath: "q/x.go", NewPath: "r/x.txt"},
		{NewPath: "cmd/x/main.go"},
	})
	slices.Sort(got)
	if want := []string{".", ".", "cmd/x", "p", "p", "q", "r"}; !slices.Equal(got, want) {
		t.Errorf("Packages = %q, want %q", got, want)
	}
}

// TestExtractGoLineDirective covers REQ-API-004: a declaration's lines are the file's own, not
// those a //line directive names.
func TestExtractGoLineDirective(t *testing.T) {
	needGo(t)
	old := memTree{"go.mod": goMod, "p/p.go": "package p\n\n//line gen.y:40\nfunc F() {}\n"}
	nw := memTree{"go.mod": goMod, "p/p.go": "package p\n\n//line gen.y:40\nfunc F(int) {}\n"}
	got, _ := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(got) != 1 || got[0].New == nil || got[0].New.Path != "p/p.go" || got[0].New.Lines.Start != 4 {
		t.Errorf("changes = %+v; want F at p/p.go line 4", got)
	}
}

// unwritable is a tree whose files cannot be written, as when two paths differ only in case on a
// case-insensitive file system.
type unwritable struct{ memTree }

func (unwritable) Write(context.Context, string, string, int64) (int64, error) {
	return 0, errors.New("open p/P.go: file exists")
}

// TestExtractGoUnwritable covers REQ-API-006: a module whose files cannot be written names its
// packages as not derived with why, and fails nothing else.
func TestExtractGoUnwritable(t *testing.T) {
	needGo(t)
	old, nw := pair(goMod)
	got, not, err := interfaces.Extractor{}.Extract(t.Context(), iface.Request{Old: old, New: unwritable{nw}, Files: changed(old, nw), Limit: iface.MaxTreeBytes})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 || len(not) != 1 || not[0].Package != "p" || !strings.Contains(not[0].Reason, "file exists") {
		t.Errorf("Extract = %+v, %+v; want p not derived because its files could not be written", got, not)
	}
}
