package interfaces_test

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language/go/interfaces"
)

func TestIgnoredGenerator(t *testing.T) {
	needGo(t)
	old, nw := pair(goMod)
	old["p/generate.go"] = "//go:build ignore\n\npackage main\n"
	nw["p/generate.go"] = "//go:build ignore\n\npackage !\n"
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(not) != 0 || len(got) != 1 || got[0].Name != "F" || got[0].Status != iface.Modified {
		t.Fatalf("ignored generator blocked the comparison: %+v, %+v", got, not)
	}
}

func TestOfflineVendor(t *testing.T) {
	needGo(t)
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "-mod=mod")
	old, nw := pair(goMod + "require example.invalid/dep v1.0.0\n")
	for _, side := range []memTree{old, nw} {
		side["vendor/modules.txt"] = "# example.invalid/dep v1.0.0\n## explicit; go 1.22\nexample.invalid/dep\n"
		side["vendor/example.invalid/dep/dep.go"] = "package dep\n"
	}
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(not) != 0 || len(got) != 1 || got[0].Name != "F" || got[0].Status != iface.Modified {
		t.Fatalf("expected F with an empty module cache and vendored dependency: %+v, %+v", got, not)
	}
}

func TestSiblingReplacement(t *testing.T) {
	needGo(t)
	const mod = goMod + "require example.invalid/shared v1.0.0\nreplace example.invalid/shared => ../shared\n"
	makeSide := func(arg string) memTree {
		return memTree{
			"app/go.mod":    mod,
			"app/api.go":    "package app\nimport \"example.invalid/shared\"\nfunc F(" + arg + ") {}\n",
			"shared/go.mod": "module example.invalid/shared\n\ngo 1.22\n",
			"shared/t.go":   "package shared\ntype T int\n",
		}
	}
	old, nw := makeSide("shared.T"), makeSide("*shared.T")
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(not) != 0 || len(got) != 1 || got[0].Name != "F" || got[0].Status != iface.Modified {
		t.Fatalf("expected F via unchanged sibling module: %+v, %+v", got, not)
	}
	limit := int64(len(nw["app/go.mod"]) + len(nw["app/api.go"]))
	got, not = extract(t, interfaces.Extractor{}, limit, old, nw)
	if len(got) != 0 || len(not) != 1 || !strings.Contains(not[0].Reason, "../shared") || !strings.Contains(not[0].Reason, "exceed") {
		t.Fatalf("expected sibling module charged to the same side budget: %+v, %+v", got, not)
	}
}

func TestReplacementByParentModule(t *testing.T) {
	needGo(t)
	makeSide := func(arg string) memTree {
		return memTree{
			"go.mod":       "module example.invalid/root\n\ngo 1.22\n",
			"t.go":         "package root\ntype T int\n",
			"tools/go.mod": "module example.invalid/tools\n\ngo 1.22\nrequire example.invalid/root v1.0.0\nreplace example.invalid/root => ../\n",
			"tools/api.go": "package tools\nimport \"example.invalid/root\"\nfunc F(" + arg + ") {}\n",
		}
	}
	old, nw := makeSide("root.T"), makeSide("*root.T")
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(not) != 0 || len(got) != 1 || got[0].Name != "F" || got[0].Status != iface.Modified {
		t.Fatalf("expected F via the parent module: %+v, %+v", got, not)
	}
	limit := int64(len(nw["tools/go.mod"]) + len(nw["tools/api.go"]) + len(nw["go.mod"]) + len(nw["t.go"]))
	got, not = extract(t, interfaces.Extractor{}, limit, old, nw)
	if len(not) != 0 || len(got) != 1 {
		t.Fatalf("expected the nested module charged once within the parent: %+v, %+v", got, not)
	}
}

func TestFailedParentReplacementFailsOnlyItsModule(t *testing.T) {
	needGo(t)
	makeSide := func(arg string) memTree {
		return memTree{
			"p/go.mod":   "module example.invalid/p\n\ngo 1.22\n",
			"p/big.txt":  strings.Repeat("x", 4096),
			"p/q/go.mod": "module example.invalid/q\n\ngo 1.22\n",
			"p/q/q.go":   "package q\nfunc Q(" + arg + ") {}\n",
			"p/s/go.mod": "module example.invalid/s\n\ngo 1.22\nrequire example.invalid/p v1.0.0\nreplace example.invalid/p => ../\n",
			"p/s/s.go":   "package s\nfunc S(" + arg + ") {}\n",
		}
	}
	old, nw := makeSide("int"), makeSide("string")
	var limit int64
	for _, f := range []string{"p/q/go.mod", "p/q/q.go", "p/s/go.mod", "p/s/s.go", "p/go.mod"} {
		limit += int64(len(nw[f]))
	}
	got, not := extract(t, interfaces.Extractor{}, limit, old, nw)
	if len(got) != 1 || got[0].Name != "Q" || len(not) != 1 || not[0].Subject != "p/s" || !strings.Contains(not[0].Reason, "exceed") {
		t.Fatalf("want Q compared and only p/s unchecked: %+v, %+v", got, not)
	}
}

func TestActivePackageIsolation(t *testing.T) {
	needGo(t)
	old, nw := pair(goMod)
	old["broken/b.go"] = "package broken\n"
	nw["broken/b.go"] = "package !\n"
	old["cmd/main.go"] = "package main\nfunc main() {}\n"
	nw["cmd/main.go"] = "package main\nfunc main() { missing() }\n"
	got, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw, changed(old, nw))
	if len(got) != 1 || got[0].Name != "F" || len(out.Unchecked) != 1 || out.Unchecked[0].Subject != "broken" || len(out.Excluded) != 1 {
		t.Fatalf("expected F, one malformed package and one excluded command, got %+v and %+v", got, out)
	}
}

func TestBrokenCommandDoesNotSuppressDeletion(t *testing.T) {
	needGo(t)
	old := memTree{"go.mod": goMod, "lost/lost.go": "package lost\nfunc X() {}\n", "cmd/main.go": "package main\nfunc main() {}\n"}
	nw := memTree{"go.mod": goMod, "cmd/main.go": "package main\nfunc main() { missing() }\n"}
	got, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw, changed(old, nw))
	if len(got) != 1 || got[0].Name != "X" || got[0].Status != iface.Removed || len(out.Unchecked) != 0 || len(out.Excluded) != 1 {
		t.Fatalf("expected X removed, command excluded, got %+v and %+v", got, out)
	}
}

func TestMixedOrMalformedPackageIsNotAConfirmedCommand(t *testing.T) {
	needGo(t)
	for _, other := range []string{"package other", "package !"} {
		head := memTree{"go.mod": goMod, "p/main.go": "package main\nfunc main() {}\n", "p/x.go": other}
		got, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, memTree{}, head, changed(memTree{}, head))
		if len(got) != 0 || len(out.Unchecked) != 1 || len(out.Excluded) != 0 {
			t.Fatalf("expected a package error for %q, got %+v and %+v", other, got, out)
		}
	}
}

func TestBadImportDirectoryIsolation(t *testing.T) {
	needGo(t)
	old, nw := pair(goMod)
	nw["bad dir/main.go"] = "package main\nfunc main(){}\n"
	nw["bad/b.go"] = "package bad\nfunc Added(){}\n"
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(got) != 2 || got[0].Name != "Added" || got[1].Name != "F" || len(not) != 1 || not[0].Subject != "bad dir" || !strings.Contains(not[0].Reason, "bad dir") {
		t.Fatalf("expected Added and F, and the bad path alone unchecked, got %+v and %+v", got, not)
	}
}

func TestKnownFailedIdentity(t *testing.T) {
	needGo(t)
	old := memTree{"go.mod": goMod, "lost/lost.go": "package lost\nfunc X(){}\n", "other/other.go": "package other\nfunc O(){}\n"}
	nw := memTree{"go.mod": goMod, "other/other.go": "package other\nfunc O(){ undefined() }\n"}
	for _, sides := range [][2]memTree{{old, nw}, {nw, old}} {
		got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, sides[0], sides[1])
		if len(got) != 1 || got[0].Name != "X" || len(not) != 1 || not[0].Subject != "other" || !strings.Contains(not[0].Reason, "undefined") {
			t.Fatalf("expected unrelated X and failed other, got %+v and %+v", got, not)
		}
	}
}

func TestMovedFailedIdentity(t *testing.T) {
	needGo(t)
	old := memTree{"a/go.mod": goMod, "a/api.go": "package api\nfunc X(){}\n", "a/lost/lost.go": "package lost\nfunc Y(){}\n"}
	nw := memTree{"b/go.mod": goMod, "b/api.go": "package api\nfunc X(){ undefined() }\n"}
	for i := range 2 {
		if i == 1 {
			nw["c/go.mod"] = goMod
			nw["c/api.go"] = "package api\nfunc X(){}\n"
		}
		got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
		if len(got) != 1 || got[0].Name != "Y" || len(not) != 2+i {
			t.Fatalf("expected only Y removed alongside unresolved move, got %+v and %+v", got, not)
		}
	}
}

func TestReplacementManifestLimit(t *testing.T) {
	needGo(t)
	oversize := "module example.invalid/shared\n\n//" + strings.Repeat("a", 16<<20)
	for _, p := range []string{"../shared", "./shared"} {
		old := memTree{}
		nw := memTree{"app/go.mod": goMod + "require example.invalid/shared v1.0.0\nreplace example.invalid/shared => " + p + "\n",
			"app/p.go": "package p\nimport _ \"example.invalid/shared\"\nfunc F(){}\n"}
		root := "shared/"
		if p == "./shared" {
			root = "app/shared/"
		}
		nw[root+"go.mod"] = oversize
		nw[root+"t.go"] = "package shared"
		got, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw, []iface.File{{NewPath: "app/p.go"}})
		if len(got) != 0 || len(out.Unchecked) != 1 || !strings.Contains(out.Unchecked[0].Reason, p) || !strings.Contains(out.Unchecked[0].Reason, "16 MiB") {
			t.Fatalf("expected oversize %q failure, got %+v and %+v", p, got, out)
		}
	}
}

func TestUnknownIdentitySuppressesDeletion(t *testing.T) {
	needGo(t)
	old := memTree{"a/go.mod": goMod, "a/api.go": "package api\nfunc X(){}\n"}
	nw := memTree{"b/api.go": "package api\nfunc X(){}\n"}
	got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
	if len(got) != 0 || len(not) != 2 {
		t.Fatalf("cannot prove removal without module identity on new side, got %+v and %+v", got, not)
	}
}

func TestReusedDirectoryWithUnrelatedFailure(t *testing.T) {
	needGo(t)
	base := memTree{"a/go.mod": goMod, "a/p.go": "package p\nfunc X(){}\n"}
	failure := memTree{"a/go.mod": "module example.com/other\n\ngo 1.22\n", "a/p.go": "package p\nfunc Other(){missing()}\n"}
	move := memTree{"a/go.mod": failure["a/go.mod"], "a/p.go": failure["a/p.go"], "b/go.mod": goMod, "b/p.go": "package p\nfunc X(i int){}\n"}
	for _, tc := range []struct {
		old, nw memTree
		want    iface.Status
	}{
		{base, move, iface.Modified},
		{move, base, iface.Modified},
		{base, failure, iface.Removed},
		{failure, base, iface.Added},
	} {
		got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, tc.old, tc.nw)
		if len(got) != 1 || got[0].Name != "X" || got[0].Status != tc.want || got[0].Package != "example.com/m" || len(not) != 1 || not[0].Subject != "a" || !strings.Contains(not[0].Reason, "missing") {
			t.Errorf("want X %s and only a unchecked, got %+v and %+v", tc.want, got, not)
		}
	}
}

func TestManifestIdentityOnLoadFailure(t *testing.T) {
	needGo(t)
	old := memTree{"a/go.mod": goMod, "a/p.go": "package p\nfunc X(){}\n"}
	for _, tc := range []struct {
		mod, dir, reason string
	}{
		{"module example.com/other\n\ngo 1.75\n", "b", "1.75"},
		{"module other\n\ngo 1.22\nreplace example.com/dep => ../../outside\n", "b", "escapes"},
		{"module example.com/other\n\ngo 1.22\n", "b/bad@name", "bad@name"},
	} {
		nw := memTree{"b/go.mod": tc.mod, tc.dir + "/p.go": "package p\nfunc Other(){}\n"}
		got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, old, nw)
		if len(got) != 1 || got[0].Name != "X" || got[0].Status != iface.Removed || len(not) != 1 || not[0].Subject != tc.dir || !strings.Contains(not[0].Reason, tc.reason) {
			t.Errorf("want X removed and %s failure, got %+v and %+v", tc.dir, got, not)
		}
	}
}

func metadataFixture(mod string) (memTree, []string) {
	tree := memTree{"a/go.mod": mod}
	var dirs []string
	for i := range 64 {
		d := fmt.Sprintf("a/p%02d", i)
		dirs = append(dirs, d)
		tree[d+"/p.go"] = "package p\nfunc X(){}"
	}
	return tree, dirs
}

func TestWorkerRequestSharesModuleMetadata(t *testing.T) {
	for _, mod := range []string{
		"module example.com/" + strings.Repeat("x", 64<<10) + "\n\ngo 1.22\n",
		goMod + "replace example.com/other => ../../" + strings.Repeat("x", 64<<10) + "\n",
	} {
		side, dirs := metadataFixture(mod)
		in, err := interfaces.PrepareInput(t.Context(), t.TempDir(), iface.Request{Old: memTree{}, New: side, Dirs: dirs, Limit: iface.MaxTreeBytes})
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(in); err != nil {
			t.Fatal(err)
		}
		if n := buf.Len(); n < 64<<10 || n > 72<<10 {
			t.Fatalf("%d bytes to pass one 64 KiB module to 64 candidates", n)
		}
		t.Logf("%d bytes for %d candidates", buf.Len(), len(dirs))
	}
}

func TestWorkerSkipsOverBudgetModule(t *testing.T) {
	needGo(t)
	for _, mod := range []string{
		"module example.com/" + strings.Repeat("x", 256<<10) + "\n\ngo 1.22\n",
		goMod + "replace example.com/other => ../../" + strings.Repeat("x", 256<<10) + "\n",
	} {
		nw, dirs := metadataFixture(mod)
		nw["z/go.mod"] = goMod
		nw["z/p.go"] = "package p\nfunc Good(){}"
		got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, memTree{}, nw)
		if len(got) != 1 || got[0].Name != "Good" || len(not) != len(dirs) {
			t.Fatalf("expected only Good and %d unchecked directories, got %d and %d", len(dirs), len(got), len(not))
		}
		for i, n := range not {
			if n.Subject != dirs[i] || !strings.Contains(n.Reason, "16 MiB") {
				t.Fatalf("expected metadata limit for %s, got %.128s", dirs[i], n.Reason)
			}
		}
	}
}

type failATree struct{ memTree }

func (m failATree) Write(ctx context.Context, root, dir string, limit int64) (int64, error) {
	if root == "a" {
		return 0, errors.New("transient write failure")
	}
	return m.memTree.Write(ctx, root, dir, limit)
}

func TestRefusedParentIsReusedOnceAnOuterParentIsWritten(t *testing.T) {
	needGo(t)
	side := func(arg string) memTree {
		return memTree{
			"go.mod":     "module example.invalid/root\n\ngo 1.22\n",
			"a/go.mod":   "module example.invalid/a\n\ngo 1.22\n",
			"a/x/go.mod": "module example.invalid/x\n\ngo 1.22\n",
			"a/x/x.go":   "package x\nfunc X(" + arg + ") {}\n",
			"b/go.mod":   "module example.invalid/b\n\ngo 1.22\nrequire example.invalid/a v1.0.0\nreplace example.invalid/a => ../a\n",
			"b/b.go":     "package b\nfunc B(" + arg + ") {}\n",
			"c/go.mod":   "module example.invalid/c\n\ngo 1.22\nrequire example.invalid/root v1.0.0\nreplace example.invalid/root => ../\n",
			"c/c.go":     "package c\nfunc C(" + arg + ") {}\n",
			"d/go.mod":   "module example.invalid/d\n\ngo 1.22\nrequire example.invalid/a v1.0.0\nreplace example.invalid/a => ../a\n",
			"d/d.go":     "package d\nfunc D(" + arg + ") {}\n",
		}
	}
	old, nw := side("int"), side("string")
	_, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, failATree{old}, failATree{nw}, changed(old, nw))
	for _, u := range out.Unchecked {
		if u.Subject == "d" {
			t.Fatalf("module d failed although a was written inside the root module copied for c: %s", u.Reason)
		}
	}
}

// lockTree makes the copy of p/c undeletable on the old side and unlocks it when the new side,
// written after the old one, is first written.
type lockTree struct {
	memTree
	locked *[]string
	lock   bool
}

func (m lockTree) Write(ctx context.Context, root, dir string, limit int64) (int64, error) {
	if !m.lock {
		for _, d := range *m.locked {
			if err := os.Chmod(d, 0o700); err != nil {
				return 0, err
			}
		}
		*m.locked = nil
	}
	n, err := m.memTree.Write(ctx, root, dir, limit)
	if err == nil && m.lock && root == "p/c" {
		d := filepath.Join(dir, "p", "c", "locked")
		*m.locked = append(*m.locked, d)
		if err := os.Chmod(d, 0o500); err != nil {
			return n, err
		}
	}
	return n, err
}

func TestModuleRemovedBeforeAFailedRemovalReportsThatFailure(t *testing.T) {
	needGo(t)
	var locked []string
	t.Cleanup(func() {
		for _, d := range locked {
			_ = os.Chmod(d, 0o700)
		}
	})
	side := func(arg string) memTree {
		return memTree{
			"go.mod":           "module example.invalid/root\n\ngo 1.22\n",
			"a/go.mod":         "module example.invalid/a\n\ngo 1.22\nrequire example.invalid/p v1.0.0\nreplace example.invalid/p => ../p\n",
			"a/a.go":           "package a\nfunc A(" + arg + ") {}\n",
			"p/go.mod":         "module example.invalid/p\n\ngo 1.22\n",
			"p/b/go.mod":       "module example.invalid/b\n\ngo 1.22\n",
			"p/b/b.go":         "package b\nfunc B(" + arg + ") {}\n",
			"p/c/go.mod":       "module example.invalid/c\n\ngo 1.22\n",
			"p/c/c.go":         "package c\nfunc C(" + arg + ") {}\n",
			"p/c/locked/f.txt": "x",
		}
	}
	old, nw := side("int"), side("string")
	_, out := run(t, interfaces.Extractor{}, iface.MaxTreeBytes, lockTree{old, &locked, true}, lockTree{nw, &locked, false}, changed(old, nw))
	var found bool
	for _, u := range out.Unchecked {
		if u.Subject != "p/b" {
			continue
		}
		found = true
		if !strings.Contains(u.Reason, "could not be replaced") {
			t.Errorf("p/b reason = %q, want the removal failure", u.Reason)
		}
	}
	if !found {
		t.Errorf("p/b is not unchecked: %+v", out.Unchecked)
	}
}
