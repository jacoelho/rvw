package packages_test

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/language/go/packages"
	"github.com/jacoelho/rvw/internal/source"
)

func TestMain(m *testing.M) {
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test Author", "GIT_AUTHOR_EMAIL": "author@example.com",
		"GIT_COMMITTER_NAME": "Test Committer", "GIT_COMMITTER_EMAIL": "committer@example.com",
	} {
		if err := os.Setenv(k, v); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

type repo struct {
	t   *testing.T
	dir string
}

// commits makes one commit of each file set, which maps a path to its content; an empty content removes
// the file.
func commits(t *testing.T, sets ...map[string]string) *repo {
	t.Helper()
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	for _, files := range sets {
		for p, content := range files {
			full := filepath.Join(r.dir, p)
			if content == "" {
				if err := os.Remove(full); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		r.git("add", "-A")
		r.git("commit", "-q", "-m", "commit")
	}
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", append([]string{"-C", r.dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %q: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) last() *source.Snapshot {
	r.t.Helper()
	open, err := source.Open(r.t.Context(), r.dir)
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() {
		if err := open.Close(); err != nil {
			r.t.Error(err)
		}
	})
	snap, err := open.Resolve(r.t.Context(), slog.New(slog.DiscardHandler), source.Last())
	if err != nil {
		r.t.Fatal(err)
	}
	return snap
}

func derive(t *testing.T, snap *source.Snapshot) packages.Graph {
	t.Helper()
	g, err := packages.Derive(t.Context(), snap)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func mark(c packages.Change) string {
	if c == packages.Unchanged {
		return ""
	}
	return " " + string(c)
}

func packageLines(g packages.Graph) []string {
	var out []string
	for _, p := range g.Packages {
		out = append(out, p.Path+mark(p.Change))
	}
	return out
}

func importLines(g packages.Graph) []string {
	var out []string
	for _, im := range g.Imports {
		out = append(out, g.Packages[im.From].Path+" > "+g.Packages[im.To].Path+mark(im.Change))
	}
	return out
}

func expect(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%s\nwant:\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func startLines(g packages.Graph) []string {
	var out []string
	for _, i := range g.Start() {
		out = append(out, g.Packages[i].Path)
	}
	return out
}

// TestChangeIsMarkedOnTheGraph covers AC-PKG-001's worked change.
func TestChangeIsMarkedOnTheGraph(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin) // without go
	r := commits(t, map[string]string{
		"go.mod":           "module example.com/m\n",
		"moved/m.go":       "package moved\n",
		"from/f.go":        "package from\n\nimport \"example.com/m/moved\"\n",
		"to/t.go":          "package to\n",
		"gone/g.go":        "package gone\n\nimport \"example.com/m/moved\"\n",
		"body/b.go":        "package body\n\nfunc F() int { return 1 }\n",
		"tested/t.go":      "package tested\n",
		"tested/t_test.go": "package tested\n",
		"still/s.go":       "package still\n\nimport \"example.com/m/body\"\n",
	}, map[string]string{
		"from/f.go":        "package from\n",
		"to/t.go":          "package to\n\nimport m \"example.com/m/moved\"\n\nvar _ = m.X\n",
		"gone/g.go":        "",
		"fresh/f.go":       "package fresh\n\nimport (\n\t\"example.com/m/to\"\n)\n",
		"body/b.go":        "package body\n\nfunc F() int { return 2 }\n",
		"tested/t_test.go": "package tested\n\nimport \"example.com/m/body\"\n",
	})
	snap := r.last()
	if !packages.Eligible(snap) {
		t.Error("Eligible = false for a change to Go packages")
	}
	g := derive(t, snap)
	expect(t, "packages", packageLines(g), []string{
		"example.com/m/body changed", "example.com/m/fresh added", "example.com/m/from changed",
		"example.com/m/gone removed", "example.com/m/moved", "example.com/m/still", "example.com/m/tested",
		"example.com/m/to changed",
	})
	expect(t, "imports", importLines(g), []string{
		"example.com/m/fresh > example.com/m/to added",
		"example.com/m/from > example.com/m/moved removed",
		"example.com/m/gone > example.com/m/moved removed",
		"example.com/m/still > example.com/m/body",
		"example.com/m/to > example.com/m/moved added",
	})
	expect(t, "start", startLines(g), []string{
		"example.com/m/fresh", "example.com/m/from", "example.com/m/gone", "example.com/m/moved", "example.com/m/to",
		"example.com/m/body",
	})
}

func TestImportsThatJoinNoPackages(t *testing.T) {
	r := commits(t, map[string]string{"go.mod": "module example.com/m\n", "b/b.go": "package b\n"}, map[string]string{
		"a/a.go": strings.Join([]string{
			"/* import \"example.com/m/b\" */", "package a", "import (", "\t\"fmt\"", "\t// \"example.com/m/b\"",
			"\t\"example.com/other/b\"", "\t\"example.com/m/a\"", "\t\"example.com/m/absent\"", ")",
			"var s = `", "import \"example.com/m/b\"", "`", "",
		}, "\n"),
		"a/a_test.go":       "package a\n\nimport \"example.com/m/b\"\n",
		"vendor/v/v.go":     "package v\n\nimport \"example.com/m/b\"\n",
		"a/testdata/x/x.go": "package x\n\nimport \"example.com/m/b\"\n",
	})
	g := derive(t, r.last())
	expect(t, "packages", packageLines(g), []string{"example.com/m/a added", "example.com/m/b"})
	expect(t, "imports", importLines(g), nil)
}

func TestImportsPastALongFileHeader(t *testing.T) {
	r := commits(t, map[string]string{"go.mod": "module m\n", "b/b.go": "package b\n", "c/c.go": "package c\n"}, map[string]string{
		"a/a.go": "/*\n" + strings.Repeat("licence text\n", 5_000) + "*/\npackage a\n\nimport \"m/b\"\nimport \"m/c\"\n\nfunc F() {}\n",
	})
	expect(t, "imports", importLines(derive(t, r.last())), []string{"m/a > m/b added", "m/a > m/c added"})
}

func TestTwoModules(t *testing.T) {
	r := commits(t, map[string]string{
		"go.mod": "module example.com/m\n", "lib/l.go": "package lib\n",
		"tools/go.mod": "module example.com/tools // comment\n", "tools/lib/l.go": "package lib\n",
	}, map[string]string{
		"tools/cmd/c.go": "package main\n\nimport (\n\t\"example.com/m/lib\"\n\t\"example.com/tools/lib\"\n\t_ \"example.com/m/tools/lib\"\n)\n",
	})
	expect(t, "imports", importLines(derive(t, r.last())), []string{
		"example.com/tools/cmd > example.com/m/lib added", "example.com/tools/cmd > example.com/tools/lib added",
	})
}

func TestModulesWithTheSamePathKeepTheirOwnImports(t *testing.T) {
	r := commits(t, map[string]string{
		"one/go.mod": "module m\n", "one/b/b.go": "package b\n",
		"two/go.mod": "module m\n", "two/b/b.go": "package b\n",
	}, map[string]string{"two/a/a.go": "package a\n\nimport \"m/b\"\n"})
	g := derive(t, r.last())
	if len(g.Imports) != 1 || g.Packages[g.Imports[0].To].Dir != "two/b" {
		t.Errorf("imports %+v of packages %+v; want one import, of two/b", g.Imports, g.Packages)
	}
}

func TestPackagesThatImportEachOtherUnderDifferentConstraints(t *testing.T) {
	r := commits(t, map[string]string{"go.mod": "module m\n"}, map[string]string{
		"a/a_linux.go": "package a\n\nimport \"m/b\"\n", "b/b.go": "//go:build darwin\n\npackage b\n\nimport \"m/a\"\n",
	})
	expect(t, "imports", importLines(derive(t, r.last())), []string{"m/a > m/b added", "m/b > m/a added"})
}

func TestImportsOfPackagesWithoutAModule(t *testing.T) {
	r := commits(t, map[string]string{
		"svc/go.mod": "module example.com/svc\n", "log/x.go": "package log\n", "example.org/b/b.go": "package b\n",
	}, map[string]string{
		"svc/s.go": "package svc\n\nimport \"log\"\n",
		"a/a.go":   "package a\n\nimport (\n\t\"example.org/b\"\n\t\"log\"\n)\n",
	})
	expect(t, "imports", importLines(derive(t, r.last())), []string{"a > example.org/b added"})
}

func TestFilesOfAPackageWithoutAModule(t *testing.T) {
	r := commits(t, map[string]string{"p/a.go": "package p\n\nvar A = 1\n", "q/q.go": "package q\n"}, map[string]string{
		"p/a.go": "", "q/a.go": "package p\n\nvar A = 1\n", "p/b.go": "package p\n", "p/b_test.go": "package p\n", "p/notes.md": "x\n",
		"main.go": "package main\n",
	})
	snap := r.last()
	got := map[string][]string{}
	for _, p := range derive(t, snap).Packages {
		for _, i := range p.Files {
			got[p.Path] = append(got[p.Path], snap.File(i).Path())
		}
		slices.Sort(got[p.Path])
	}
	for p, want := range map[string][]string{".": {"main.go"}, "p": {"p/b.go", "p/b_test.go", "q/a.go"}, "q": {"q/a.go"}} {
		expect(t, "files of "+p, got[p], want)
	}
}

func TestEligible(t *testing.T) {
	for name, want := range map[string]bool{
		"a.go": true, "a_test.go": false, "go.mod": false, "vendor/x/x.go": false, "p/testdata/x.go": false, "notes.txt": false,
	} {
		t.Run(name, func(t *testing.T) {
			r := commits(t, map[string]string{"other.txt": "x\n"}, map[string]string{name: "package p\n"})
			if got := packages.Eligible(r.last()); got != want {
				t.Errorf("Eligible = %v; want %v", got, want)
			}
		})
	}
}

func TestAnUnreadableFileGivesNoGraph(t *testing.T) {
	r := commits(t, map[string]string{"go.mod": "module m\n", "a/a.go": "package a\n"}, map[string]string{"b/b.go": "package b\n"})
	snap := r.last()
	id := r.git("rev-parse", "HEAD:a/a.go")
	if err := os.Remove(filepath.Join(r.dir, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
	g, err := packages.Derive(t.Context(), snap)
	if err == nil || !strings.Contains(err.Error(), "a/a.go") || !strings.Contains(err.Error(), "missing") || len(g.Packages) > 0 {
		t.Errorf("Derive = %d packages, %v; want none and an error that names the missing a/a.go", len(g.Packages), err)
	}
}
