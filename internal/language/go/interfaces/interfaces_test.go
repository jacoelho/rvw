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
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language/go/interfaces"
	"github.com/jacoelho/rvw/internal/source"
)

func TestMain(m *testing.M) {
	if code, active := interfaces.RunWorker(); active {
		os.Exit(code)
	}
	os.Exit(m.Run())
}

// memTree is a tree held in memory: path → contents.
type memTree map[string]string

func (m memTree) Exists(_ context.Context, p string) (bool, error) {
	_, ok := m[p]
	return ok, nil
}

func (m memTree) Files(_ context.Context, dir string) ([]string, error) {
	var result []string
	for p := range m {
		if path.Dir(p) == dir {
			result = append(result, path.Base(p))
		}
	}
	return result, nil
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
	Verdict  iface.Verdict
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
		out[k] = row{Name: e.Name, Status: e.Status, Verdict: e.Verdict, Old: site(e.Old), New: site(e.New)}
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
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	want := []row{
		{Name: "Emb", Status: iface.Modified, Verdict: iface.VerdictBreaking, Old: "emb.go:03-03", New: "emb.go:03-03"},
		{Name: "Emb2", Status: iface.Modified, Verdict: iface.VerdictCompatible, Old: "emb2.go:03-03", New: "emb2.go:03-03"},
		{Name: "F", Status: iface.Modified, Verdict: iface.VerdictBreaking, Old: "a.go:03-03", New: "a.go:03-03"},
		{Name: "N", Status: iface.Added, Verdict: iface.VerdictCompatible, New: "a.go:09-12"},
		{Name: "T.M", Status: iface.Removed, Verdict: iface.VerdictBreaking, Old: "a.go:07-07"},
	}
	g := rows(got)
	slices.SortFunc(g, func(a, b row) int { return strings.Compare(a.Name, b.Name) })
	if !reflect.DeepEqual(g, want) {
		t.Errorf("changes =\n%+v\nwant\n%+v", g, want)
	}
	if len(not) != 1 || not[0].Subject != "b" || !strings.Contains(not[0].Reason, "b.go:3") || !strings.Contains(not[0].Reason, "undefined") {
		t.Errorf("not derived = %+v; want b with its type error", not)
	}
}

func extract(t *testing.T, x interfaces.Extractor, limit int64, old, nw memTree) ([]iface.Extracted, []iface.NotDerived) {
	t.Helper()
	got, out := run(t, x, limit, old, nw, changed(old, nw))
	return got, out.Unchecked
}

func run(t *testing.T, x interfaces.Extractor, limit int64, old, nw iface.Tree, files []iface.File) ([]iface.Extracted, iface.Outcome) {
	t.Helper()
	var got []iface.Extracted
	out, err := x.Extract(t.Context(), iface.Request{Old: old, New: nw, Dirs: x.Candidates(files), Limit: limit, Emit: func(pkg string, rows []iface.Extracted) bool {
		got = append(got, rows...)
		return true
	}})
	if err != nil {
		t.Fatal(err)
	}
	return got, out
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
	if len(not) != 1 || not[0].Subject != "p" || !strings.Contains(not[0].Reason, "exceed 100 bytes") {
		t.Errorf("not derived = %+v; want p over the limit", not)
	}
}

// TestExtractGoIsolated covers REQ-API-003: a toolchain line, a go.work naming a missing module
// and a cgo file neither stop the offline load nor fetch anything.
func TestExtractGoIsolated(t *testing.T) {
	needGo(t)
	telemetry := t.TempDir()
	t.Setenv("TEST_TELEMETRY_DIR", telemetry)
	t.Cleanup(func() {
		if files, err := os.ReadDir(telemetry); err != nil || len(files) != 0 {
			t.Errorf("toolchain used inherited telemetry directory: %v, %v", files, err)
		}
	})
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

func TestCandidates(t *testing.T) {
	t.Parallel()
	got := interfaces.Extractor{}.Candidates([]iface.File{
		{OldPath: "a.go", NewPath: "a.go"},
		{OldPath: "p/p_test.go", NewPath: "p/p_test.go"},
		{OldPath: "q/x.go", NewPath: "r/x.txt"},
		{NewPath: "cmd/x/main.go"},
		{NewPath: "other/x.GO"},
		{NewPath: "p/testdata/src/a/a.go"},
		{NewPath: "_old/a.go"},
		{NewPath: "s/.hidden/a.go"},
	})
	slices.Sort(got)
	if want := []string{".", "cmd/x", "q"}; !slices.Equal(got, want) {
		t.Errorf("Candidates = %q, want %q", got, want)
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
	got, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, unwritable{nw}, changed(old, nw))
	not := out.Unchecked
	if len(got) != 0 || len(not) != 1 || not[0].Subject != "p" || !strings.Contains(not[0].Reason, "file exists") {
		t.Errorf("Extract = %+v, %+v; want p not derived because its files could not be written", got, not)
	}
}

func TestSideEvidence(t *testing.T) {
	needGo(t)
	old := memTree{"go.mod": goMod, "p/p.go": "package p\nfunc F() {}"}
	for name, tc := range map[string]struct {
		nw      memTree
		failure string
		exclude bool
	}{
		"deleted":        {nw: memTree{}},
		"malformed":      {nw: memTree{"go.mod": goMod, "p/p.go": "package !"}, failure: "p.go:1"},
		"missing module": {nw: memTree{"p/p.go": "package p\nfunc F(int) {}"}, failure: "go.mod"},
		"non-library":    {nw: memTree{"go.mod": goMod, "p/p.go": "package main\nfunc main() {}"}, exclude: true},
		"build excluded": {nw: memTree{"go.mod": goMod, "p/p.go": "//go:build ignore\n\npackage p"}, failure: "build constraints"},
	} {
		t.Run(name, func(t *testing.T) {
			got, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, tc.nw, changed(old, tc.nw))
			switch {
			case tc.failure != "":
				if len(got) != 0 || len(out.Unchecked) != 1 || !strings.Contains(out.Unchecked[0].Reason, "new:") || !strings.Contains(out.Unchecked[0].Reason, tc.failure) {
					t.Errorf("want unchecked new side with %q, got %+v and %+v", tc.failure, got, out)
				}
			case tc.exclude:
				if len(got) != 0 || len(out.Unchecked) != 0 || len(out.Excluded) != 1 || !strings.Contains(out.Excluded[0], "main") {
					t.Errorf("want excluded command, got %+v and %+v", got, out)
				}
			default:
				if len(got) != 1 || len(out.Unchecked) != 0 || got[0].Status != iface.Removed || got[0].Name != "F" {
					t.Errorf("want removed F, got %+v and %+v", got, out)
				}
			}
		})
	}
}

func TestMatchPackages(t *testing.T) {
	needGo(t)
	x := interfaces.Extractor{}
	before := "package p\nfunc F(){}"
	after := "package p\nfunc F(int){}"
	old := memTree{"a/go.mod": goMod, "a/p.go": before}
	move := memTree{"b/go.mod": goMod, "b/p.go": after}
	got, not := extract(t, x, iface.MaxTreeBytes, old, move)
	if len(got) != 1 || len(not) != 0 || got[0].Status != iface.Modified || got[0].Old.Path != "a/p.go" || got[0].New.Path != "b/p.go" {
		t.Errorf("want moved F, got %+v and %+v", got, not)
	}
	rename := memTree{"a/go.mod": "module example.com/renamed\n\ngo 1.22\n", "a/p.go": after}
	got, not = extract(t, x, iface.MaxTreeBytes, old, rename)
	if len(not) != 0 || len(got) != 2 || got[0].Status != iface.Removed || got[0].Package != "example.com/m" || got[1].Status != iface.Added || got[1].Package != "example.com/renamed" {
		t.Errorf("want removed and added F, got %+v and %+v", got, not)
	}
	rename["a/p.go"] = before
	if dirs := x.Candidates(changed(old, rename)); len(dirs) != 0 {
		t.Errorf("manifest-only directories %q", dirs)
	}
	move["a/go.mod"] = goMod
	move["a/p.go"] = after
	got, not = extract(t, x, iface.MaxTreeBytes, old, move)
	if len(got) != 0 || len(not) != 2 || !strings.Contains(not[0].Reason, "duplicate") || !strings.Contains(not[1].Reason, "duplicate") {
		t.Errorf("want two ambiguous directories, got %+v and %+v", got, not)
	}
	broken := memTree{"b/go.mod": goMod, "b/p.go": "package !"}
	got, not = extract(t, x, iface.MaxTreeBytes, old, broken)
	if len(got) != 0 || len(not) != 2 {
		t.Errorf("want no removal on unresolved destination, got %+v and %+v", got, not)
	}
}

func TestDriverAndScope(t *testing.T) {
	needGo(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "invoked")
	driver := filepath.Join(dir, "gopackagesdriver")
	if err := os.WriteFile(driver, []byte("#!/bin/sh\n: > \"$MARKER\"\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MARKER", marker)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("GOOS", "darwin")
	t.Setenv("GOARCH", "arm64")
	for _, configured := range []string{"", driver} {
		t.Setenv("GOPACKAGESDRIVER", configured)
		old, nw := pair(goMod)
		got, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw, changed(old, nw))
		if len(got) != 1 || len(out.Unchecked) != 0 || !strings.Contains(out.Scope, "go1.") || !strings.Contains(out.Scope, "darwin/arm64 · cgo off · workspace off") {
			t.Errorf("want F under darwin/arm64, got %+v and %+v", got, out)
		}
		if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("packages driver marker: %v", err)
		}
	}
}

func TestLocalReplacement(t *testing.T) {
	needGo(t)
	for _, target := range []string{"../escape", t.TempDir()} {
		old, nw := pair(goMod + "replace example.invalid/x => " + target + "\n")
		got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
		if len(got) != 0 || len(not) != 1 || !strings.Contains(not[0].Reason, "escapes") {
			t.Errorf("want rejected replacement, got %+v and %+v", got, not)
		}
	}
}

func TestDeclarationFacts(t *testing.T) {
	needGo(t)
	const prefix = "package p\ntype I interface{M()}\ntype T struct{}\ntype Other struct{}\n"
	old := memTree{"go.mod": goMod, "p.go": prefix + `func (T) M(){}
func (Other) M(int){}
func F(){}
const N=1
func Generic[T any](x T){}
func Same(x int){}
type S struct { Field int }
type A = int
`}
	nw := memTree{"go.mod": goMod, "p.go": prefix + `func (*T) M(){}
func (Other) M(string){}
var F func()
const N=2
func Generic[T comparable](x T){}
func Same(y int){}
type S struct { Field string }
type A = string
`}
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	want := map[string]string{
		"F":       "function to variable",
		"N":       "value changed from 1 to 2",
		"T":       "no longer implements I",
		"T.M":     "Receiver changed from T to *T",
		"Other.M": "Parameter 1 changed from int to string",
		"Generic": "constraint 1 changed from any to comparable",
		"S.Field": "field type changed from int to string",
		"A":       "alias type changed from int to string",
	}
	if len(not) != 0 || len(got) != len(want) {
		t.Errorf("unexpected findings %+v and %+v", got, not)
	}
	for _, e := range got {
		msg, ok := want[e.Name]
		if !ok || !strings.Contains(strings.Join(e.Messages, " "), msg) || e.Status != iface.Modified || e.Old == nil || e.New == nil || (e.Verdict == iface.VerdictBreaking) == (e.Name == "F") {
			t.Errorf("want modified %q with %q and apidiff verdict, got %+v", e.Name, msg, e)
		}
		delete(want, e.Name)
	}
	if len(want) > 0 {
		t.Errorf("missing findings %v", want)
	}
}

func TestPromotionProof(t *testing.T) {
	needGo(t)
	const hosts = `package p
type Emb struct{ base }
type Shadow struct{ base }
func (Shadow) Extra() {}
type Ambiguous struct{ base; other }
type other struct{}
func (other) Extra(){}
`
	const base = "package p\ntype base struct{}\n"
	old := memTree{"go.mod": goMod, "emb.go": hosts, "base.go": base + "func (base) Extra(){}"}
	nw := memTree{"go.mod": goMod, "emb.go": hosts, "base.go": base}
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(not) != 0 {
		t.Fatal(not)
	}
	var found bool
	for _, e := range got {
		switch e.Name {
		case "Emb":
			found = true
			if e.Old == nil || e.Old.Path != "emb.go" || e.OldCause == nil || e.OldCause.Path != "base.go" || e.OldCause.Lines.Start != 3 || e.NewCause != nil || !strings.Contains(strings.Join(e.Messages, " "), "Emb lost Extra") {
				t.Errorf("expected removed method as cause, got %+v", e)
			}
		case "Shadow":
			t.Errorf("shadowed method treated as promoted: %+v", e)
		case "Ambiguous":
			if e.OldCause != nil || e.NewCause != nil || e.Verdict != iface.VerdictCompatible {
				t.Errorf("unchanged other.Extra must not be linked: %+v", e)
			}
		}
	}
	if !found {
		t.Fatalf("missing Emb finding in %+v", got)
	}
}

func TestSuppressedIdentity(t *testing.T) {
	needGo(t)
	old := memTree{"a/go.mod": goMod, "a/p.go": "package p\nfunc F(){}"}
	for _, source := range []string{"package main\nfunc main(){}", "package !"} {
		nw := memTree{"a/go.mod": goMod, "a/p.go": source, "b/go.mod": goMod, "b/p.go": "package p\nfunc F(int){}"}
		for _, pair := range [][2]memTree{{old, nw}, {nw, old}} {
			got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, pair[0], pair[1])
			if len(got) != 0 || len(not) == 0 || not[len(not)-1].Subject != "b" {
				t.Errorf("%s: inferred addition or removal without proof: %+v %+v", source, got, not)
			}
		}
	}
}

func TestCancellationStopsGo(t *testing.T) {
	stopGo(t, context.Canceled)
}

func TestDeadlineStopsGo(t *testing.T) {
	stopGo(t, context.DeadlineExceeded)
}

// endingContext ends with err when done closes, so that a test ends it at a known point instead of after a time.
type endingContext struct {
	context.Context
	done chan struct{}
	err  error
}

func (c *endingContext) Done() <-chan struct{} { return c.done }

func (c *endingContext) Err() error {
	select {
	case <-c.done:
		return c.err
	default:
		return nil
	}
}

func stopGo(t *testing.T, want error) {
	t.Helper()
	bin, scratch := t.TempDir(), t.TempDir()
	marker := filepath.Join(bin, "pid")
	const block = `#!/bin/sh
if [ "$1" = env ] && [ "$2" = GOVERSION ]; then
	printf 'go1.27.4\ndarwin\narm64\n'
	exit 0
fi
/bin/sleep 60 &
echo $$ $! >> "$PID_LOG"
wait
`
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(block), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("PID_LOG", marker)
	old, nw := pair(goMod)
	ctx := &endingContext{Context: t.Context(), done: make(chan struct{}), err: want}
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := interfaces.Extractor{TempDir: scratch}.Extract(ctx, iface.Request{Old: old, New: nw, Limit: iface.MaxTreeBytes, Dirs: []string{"p"}})
		done <- err
	}()
	for late := time.After(time.Minute); ; {
		if data, err := os.ReadFile(marker); err == nil && len(data) > 0 {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("load ended before cancellation: %v", err)
		case <-late:
			close(ctx.done)
			t.Fatalf("go did not start within a minute: %v", <-done)
		case <-time.After(time.Millisecond):
		}
	}
	stop := time.Now()
	close(ctx.done)
	if err := <-done; !errors.Is(err, want) {
		t.Fatalf("unexpected cancellation result: %v", err)
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	for s := range strings.FieldsSeq(string(data)) {
		pid, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			t.Errorf("go child %d remains after cancellation: %v", pid, err)
		}
	}
	if files, err := os.ReadDir(scratch); err != nil || len(files) != 0 {
		t.Fatalf("scratch files left after cancellation: %v %v", files, err)
	}
	t.Logf("startup and materialisation %s, cancellation through cleanup %s", stop.Sub(start), time.Since(stop))
}

type partialTree struct{ memTree }

func (m partialTree) Write(ctx context.Context, root, dir string, limit int64) (int64, error) {
	if root == "a" {
		return 80, errors.New("partial write")
	}
	return m.memTree.Write(ctx, root, dir, limit)
}

func TestPartialWritesCountAgainstLimit(t *testing.T) {
	old, nw := memTree{}, memTree{"a/go.mod": goMod, "a/p.go": "package p", "b/go.mod": goMod, "b/p.go": "package p\nfunc F(){}"}
	got, out := run(t, interfaces.Extractor{}, 100, old, partialTree{nw}, changed(old, nw))
	if len(got) != 0 || len(out.Unchecked) != 2 || !strings.Contains(out.Unchecked[0].Reason, "partial write") || !strings.Contains(out.Unchecked[1].Reason, "exceed 100 bytes") {
		t.Errorf("want partial write and over-limit directory, got %+v and %+v", got, out)
	}
}

func TestOversizedPackage(t *testing.T) {
	needGo(t)
	old := memTree{"go.mod": goMod}
	nw := memTree{"go.mod": goMod, "a/a.go": "package a\nfunc F" + strings.Repeat("x", int(iface.MaxRowBytes)) + "(){}", "b/b.go": "package b\nfunc Small(){}"}
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(got) != 1 || got[0].Name != "Small" || len(not) != 1 || not[0].Subject != "example.com/m/a" {
		t.Fatalf("want one oversized package, then Small, got %d rows and %+v", len(got), not)
	}
}

func TestChangeBudget(t *testing.T) {
	needGo(t)
	var many strings.Builder
	many.WriteString("package a\n")
	for i := range 5001 {
		fmt.Fprintf(&many, "func F%d() {}\n", i)
	}
	nw := memTree{"go.mod": goMod, "a/a.go": many.String(), "b/b.go": "package b\nfunc Small(){}"}
	r := iface.Derive(t.Context(), interfaces.Extractor{}, iface.Request{Old: memTree{}, New: nw, Dirs: []string{"a", "b"}}, nil, nil)
	if r.Compared != 0 || len(r.Symbols) != 0 || len(r.Unchecked) != 1 || r.Unchecked[0].Subject != "example.com/m/a" || !strings.Contains(r.Unchecked[0].Reason, "5000") || !strings.Contains(r.Unchecked[0].Reason, "2 total") {
		t.Fatalf("want no retained partial package, got %d symbols and %+v", len(r.Symbols), r.Unchecked)
	}
}

func TestAddedPromotionOfUnchangedExportedMethod(t *testing.T) {
	needGo(t)
	const base = "package p\ntype Base struct{}\nfunc (Base) Extra(){}\n"
	for _, hosts := range []string{"type Emb struct{}", "type Emb struct{}\ntype Other struct{}"} {
		old := memTree{"go.mod": goMod, "p.go": base + hosts}
		nw := memTree{"go.mod": goMod, "p.go": base + strings.ReplaceAll(hosts, "struct{}", "struct{Base}")}
		got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
		if len(not) != 0 {
			t.Fatal(not)
		}
		found := false
		for _, e := range got {
			if e.Name == "Base.Extra" {
				t.Fatalf("unchanged method received a finding: %+v", e)
			}
			if !strings.Contains(strings.Join(e.Messages, " "), "Base.Extra: added") {
				continue
			}
			found = true
			if strings.Contains(hosts, "Other") {
				if e.Name != "" || e.Old != nil || e.New != nil {
					t.Errorf("ambiguous promotion should be a diagnostic: %+v", e)
				}
			} else if e.Name != "Emb" || e.New == nil || e.New.Lines.Start != 4 || e.NewCause != nil || e.OldCause != nil {
				t.Errorf("want host with no changed method link: %+v", e)
			}
		}
		if !found {
			t.Errorf("missing promotion in %+v", got)
		}
	}
}

func TestInvalidDirectoryPreservesGoodComparison(t *testing.T) {
	needGo(t)
	old := memTree{"ok/go.mod": goMod, "ok/p.go": "package p\nfunc Good(){}"}
	nw := memTree{"ok/go.mod": goMod, "ok/p.go": "package p\nfunc Good(int){}", "bad\xff/p.go": "package bad"}
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(got) != 1 || got[0].Name != "Good" || len(not) != 1 || not[0].Subject != "bad\xff" || !strings.Contains(not[0].Reason, "UTF-8") {
		t.Fatalf("want one comparison and an unchecked directory, got %+v %+v", got, not)
	}
}
