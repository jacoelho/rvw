package symbols_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/lsp/lsptest"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/symbols"
)

// declaring is a language server that gives the same declarations for every text.
func declaring(symbols string) string { return lsptest.Replies(`"result":` + symbols) }

func TestChangesOfOneSide(t *testing.T) {
	r := newTestRepo(t)
	r.write("removed.go", "package p\nfunc F(){}\n")
	r.commit("base")
	r.remove("removed.go")
	r.write("added.go", "package q\nfunc F(){}\nvar x = 1\n")
	r.commit("head")
	v := r.review()
	lsptest.Install(t, "gopls", declaring(`[{"name":"F","kind":12,"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":10}},"selectionRange":{"start":{"line":1,"character":5},"end":{"line":1,"character":6}}}]`))
	for path, want := range map[string]symbols.Change{
		"removed.go": {Name: "F", Old: &symbols.Site{Line: 2, First: 2}},
		"added.go":   {Name: "F", New: &symbols.Site{Line: 2, First: 2}},
	} {
		if got := v.changes(path, false); !reflect.DeepEqual(got, symbols.Changes{Entries: []symbols.Change{want}}) {
			t.Errorf("%s: got %+v, want only %+v", path, got, want)
		}
	}
}

func TestChangesNotAvailable(t *testing.T) {
	r := newTestRepo(t)
	r.write("from.go", "package from\nfunc X(){}\n")
	r.write("to.txt", "package to\nfunc Y(){}\n")
	r.write("from.rs", "fn run() {}\nfn two() {}\nfn three() {}\n")
	r.write("huge.go", "package huge\n"+strings.Repeat("\n", 19999)+"func Big(){}\n")
	r.write("a.go", "package a\n")
	r.write("a.ts", "let a = 1\n")
	r.commit("base")
	r.git("mv", "from.go", "from.txt")
	r.git("mv", "to.txt", "to.go")
	r.git("mv", "from.rs", "to.ts")
	r.write("huge.go", "package huge\n"+strings.Repeat("\n", 19999)+"func Bigger(){}\n")
	r.write("a.go", "package b\n")
	r.write("a.ts", "let a = 2\n")
	r.write("node_modules/vendor.go", "package v\n")
	r.write("text.txt", "package t\n")
	r.write("bin.go", "\x00")
	if err := os.Symlink("a.go", filepath.Join(r.dir, "link.go")); err != nil {
		t.Fatal(err)
	}
	r.commit("head")
	v := r.review()
	lsptest.Install(t, "gopls", "")
	for name, tc := range map[string]struct {
		path, want string
		since      bool
	}{
		"to a file without a server":   {path: "from.txt", want: "changes the file's language"},
		"from a file without a server": {path: "to.go", want: "changes the file's language"},
		"to another server":            {path: "to.ts", want: "changes the file's language"},
		"binary":                       {path: "bin.go", want: "no text diff"},
		"symbolic link":                {path: "link.go", want: "Only regular files"},
		"large":                        {path: "huge.go", want: "20,000"},
		"vendored":                     {path: "node_modules/vendor.go", want: "Vendored"},
		"another language":             {path: "text.txt", want: "only for Go, Rust and TypeScript"},
		"since the last review":        {path: "a.go", since: true, want: "Show all changes"},
		"server not installed":         {path: "a.ts", want: "Changed symbols are not available: old side: tsc 7 or later is not on PATH."},
	} {
		if got := v.changes(tc.path, tc.since); !strings.Contains(got.Unavailable, tc.want) || len(got.Entries) > 0 {
			t.Errorf("%s: got %+v, want the reason %q", name, got, tc.want)
		}
	}
}

func TestLongNamesAreOmitted(t *testing.T) {
	r := newTestRepo(t)
	r.write("b.txt", "b\n")
	r.commit("base")
	r.write("a.go", "package p\nvar X = 1\nvar After = 2\n")
	r.commit("head")
	v := r.review()
	symbol := func(name, line string) string {
		return `{"name":"` + name + `","kind":13,"range":{"start":{"line":` + line + `,"character":0},"end":{"line":` + line + `,"character":9}},"selectionRange":{"start":{"line":` + line + `,"character":4},"end":{"line":` + line + `,"character":5}}}`
	}
	lsptest.Install(t, "gopls", declaring("["+symbol(strings.Repeat("X", 265000), "1")+","+symbol("After", "2")+"]"))
	got := v.changes("a.go", false)
	want := symbols.Changes{Entries: []symbols.Change{{Name: "After", New: &symbols.Site{Line: 3, First: 3}}}, Omitted: 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %d entries, %d omitted, %q; want only After and 1 omitted", len(got.Entries), got.Omitted, got.Unavailable)
	}
}

func TestChangeGoesToItsOwnLines(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.rs", "impl A {\nfn run() {\n    old()\n}\n// old\n}\n")
	r.commit("base")
	r.write("a.rs", "impl A {\nfn run() {\n    new()\n}\n// new\n}\n")
	r.commit("head")
	v := r.review()
	lsptest.Install(t, "rust-analyzer", declaring(`[{"name":"impl A","kind":19,"range":{"start":{"line":0,"character":0},"end":{"line":5,"character":1}},"selectionRange":{"start":{"line":0,"character":5},"end":{"line":0,"character":6}},"children":[{"name":"run","kind":12,"range":{"start":{"line":1,"character":0},"end":{"line":3,"character":1}},"selectionRange":{"start":{"line":1,"character":3},"end":{"line":1,"character":6}}}]}]`))
	want := symbols.Changes{Entries: []symbols.Change{
		{Name: "impl A", Old: &symbols.Site{Line: 1, First: 5}, New: &symbols.Site{Line: 1, First: 5}},
		{Name: "impl A::run", Old: &symbols.Site{Line: 2, First: 3}, New: &symbols.Site{Line: 2, First: 3}},
	}}
	if got := v.changes("a.rs", false); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want impl A at its line 5 and run at its line 3", got)
	}
}

func TestAskerWithoutLanguageServersStartsNone(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.go", "package a\nfunc F() {}\n")
	r.commit("base")
	r.write("a.go", "package a\nfunc F() { F() }\n")
	r.commit("head")
	v := r.review()
	started := filepath.Join(t.TempDir(), "started")
	lsptest.Install(t, "gopls", "touch "+started+"\n")
	d, err := v.snap.Diff(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	off := symbols.Asker{NoLanguageServers: true}
	if got := off.Changes(t.Context(), v.snap, 0, d, false); !strings.Contains(got.Unavailable, "--no-lsp") {
		t.Errorf("changes: got %+v, want --no-lsp as the reason", got)
	}
	if got := off.Definitions(t.Context(), v.snap, 0, source.SideNew, 2); !strings.Contains(got.Unavailable, "--no-lsp") {
		t.Errorf("definitions: got %+v, want --no-lsp as the reason", got)
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Errorf("a language server started: %v", err)
	}
}
