package server_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// serverReplying installs a language server that gives the same declarations for every text.
func serverReplying(t *testing.T, name, symbols string) {
	t.Helper()
	bin := t.TempDir()
	script := `#!/bin/bash
reply() { printf 'Content-Length: %d\r\n\r\n%s' "${#1}" "$1"; }
reply '{"id":1,"result":{"capabilities":{"positionEncoding":"utf-8"}}}'
reply '{"id":2,"result":` + symbols + `}'
cat >/dev/null
`
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
}

func TestFileSymbols(t *testing.T) {
	r := newTestRepo(t)
	r.write("removed.go", "package p\nfunc F(){}\n")
	r.write("from.go", "package from\nfunc X(){}\n")
	r.write("to.txt", "package to\nfunc Y(){}\n")
	r.write("bad.go", "package p\nfunc F(){}\n")
	r.write("huge.go", "package huge\n"+strings.Repeat("\n", 19999)+"func Big(){}\n")
	r.commit("base")
	r.remove("removed.go")
	r.git("mv", "from.go", "from.txt")
	r.git("mv", "to.txt", "to.go")
	r.write("added.go", "package q\nfunc F(){}\nvar x = 1\n")
	r.write("huge.go", "package huge\n"+strings.Repeat("\n", 19999)+"func Bigger(){}\n")
	r.write("node_modules/vendor.go", "package v\n")
	r.write("text.txt", "package t\n")
	r.write("bin.go", "\x00")
	r.remove("bad.go")
	if err := os.Symlink("added.go", filepath.Join(r.dir, "link.go")); err != nil {
		t.Fatal(err)
	}
	r.commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	session := f.session()
	serverReplying(t, "gopls", `[{"name":"F","kind":12,"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":10}},"selectionRange":{"start":{"line":1,"character":5},"end":{"line":1,"character":6}}}]`)
	for path, want := range map[string]string{
		"removed.go":             `{"entries":[{"old":{"line":2,"first":2},"name":"F"}],"omitted":0}`,
		"added.go":               `{"entries":[{"new":{"line":2,"first":2},"name":"F"}],"omitted":0}`,
		"from.txt":               "changes the file's language",
		"to.go":                  "changes the file's language",
		"bin.go":                 "no text diff",
		"link.go":                "Only regular files",
		"huge.go":                "20,000",
		"node_modules/vendor.go": "Vendored",
		"text.txt":               "only for Go, Rust and TypeScript",
	} {
		resp := f.do(http.MethodGet, "/api/file/symbols?i="+strconv.Itoa(session.fileIndex(t, path)), "")
		f.mustStatus(resp, http.StatusOK, "GET /api/file/symbols")
		if !strings.Contains(string(resp.body), want) {
			t.Errorf("%s: got %.300s, want %s", path, resp.body, want)
		}
	}
}

func TestSymbolsReplyIsBounded(t *testing.T) {
	r := newTestRepo(t)
	r.write("b.txt", "b\n")
	r.commit("base")
	r.write("a.go", "package p\nvar X = 1\nvar After = 2\n")
	r.commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	symbol := func(name, line string) string {
		return `{"name":"` + name + `","kind":13,"range":{"start":{"line":` + line + `,"character":0},"end":{"line":` + line + `,"character":9}},"selectionRange":{"start":{"line":` + line + `,"character":4},"end":{"line":` + line + `,"character":5}}}`
	}
	serverReplying(t, "gopls", "["+symbol(strings.Repeat("X", 265000), "1")+","+symbol("After", "2")+"]")
	resp := f.do(http.MethodGet, "/api/file/symbols?i="+strconv.Itoa(f.session().fileIndex(t, "a.go")), "")
	f.mustStatus(resp, http.StatusOK, "GET /api/file/symbols")
	if want := `{"entries":[{"new":{"line":3,"first":3},"name":"After"}],"omitted":1}`; strings.TrimSpace(string(resp.body)) != want {
		t.Fatalf("got %.300s, want %s", resp.body, want)
	}
}

// The server answers with fixed ranges, so the fixture's own lines give the expected ones.
func TestLanguageServerSymbols(t *testing.T) {
	const symbols = `[{"name":"run","kind":12,"range":{"start":{"line":1,"character":0},"end":{"line":3,"character":1}},"selectionRange":{"start":{"line":1,"character":3},"end":{"line":1,"character":6}}}]`
	r := newTestRepo(t)
	r.write("a.rs", "use b::c;\nfn run() {\n    old()\n}\n")
	r.write("from.rs", "fn run() {}\nfn two() {}\nfn three() {}\n")
	r.write("a.ts", "let a = 1\n")
	r.commit("base")
	r.write("a.rs", "use b::c;\nfn run() {\n    new()\n}\n")
	r.write("a.ts", "let a = 2\n")
	r.git("mv", "from.rs", "to.ts")
	r.commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	session := f.session()
	serverReplying(t, "rust-analyzer", symbols)
	for path, want := range map[string]string{
		"a.rs":  `{"entries":[{"old":{"line":2,"first":3},"new":{"line":2,"first":3},"name":"run"}],"omitted":0}`,
		"a.ts":  `"unavailable":"Changed symbols are not available: old side: tsc 7 or later is not on PATH."`,
		"to.ts": "changes the file's language",
	} {
		resp := f.do(http.MethodGet, "/api/file/symbols?i="+strconv.Itoa(session.fileIndex(t, path)), "")
		f.mustStatus(resp, http.StatusOK, "GET /api/file/symbols")
		if !strings.Contains(string(resp.body), want) {
			t.Errorf("%s: got %s, want %s", path, resp.body, want)
		}
	}
}

func TestSymbolGoesToItsOwnChange(t *testing.T) {
	const symbols = `[{"name":"impl A","kind":19,"range":{"start":{"line":0,"character":0},"end":{"line":5,"character":1}},"selectionRange":{"start":{"line":0,"character":5},"end":{"line":0,"character":6}},"children":[{"name":"run","kind":12,"range":{"start":{"line":1,"character":0},"end":{"line":3,"character":1}},"selectionRange":{"start":{"line":1,"character":3},"end":{"line":1,"character":6}}}]}]`
	r := newTestRepo(t)
	r.write("a.rs", "impl A {\nfn run() {\n    old()\n}\n// old\n}\n")
	r.commit("base")
	r.write("a.rs", "impl A {\nfn run() {\n    new()\n}\n// new\n}\n")
	r.commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	session := f.session()
	serverReplying(t, "rust-analyzer", symbols)
	resp := f.do(http.MethodGet, "/api/file/symbols?i="+strconv.Itoa(session.fileIndex(t, "a.rs")), "")
	f.mustStatus(resp, http.StatusOK, "GET /api/file/symbols")
	for _, want := range []string{`"new":{"line":1,"first":5},"name":"impl A"`, `"new":{"line":2,"first":3},"name":"impl A::run"`} {
		if !strings.Contains(string(resp.body), want) {
			t.Errorf("got %s, want %s", resp.body, want)
		}
	}
}

func TestNoLanguageServers(t *testing.T) {
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	for _, name := range []string{"gopls", "rust-analyzer"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/bash\ntouch "+started+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	r := newTestRepo(t)
	r.write("a.rs", "fn a() {}\n")
	r.write("a.go", "package a\nfunc F() {}\n")
	r.commit("base")
	r.write("a.rs", "fn b() {}\n")
	r.write("a.go", "package a\nfunc F() { F() }\n")
	r.commit("head")
	f := newFixture(t, r, fixtureOptions{noLanguageServers: true})
	f.serveHandler()
	session := f.session()
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	for _, path := range []string{"a.rs", "a.go"} {
		resp := f.do(http.MethodGet, "/api/file/symbols?i="+strconv.Itoa(session.fileIndex(t, path)), "")
		f.mustStatus(resp, http.StatusOK, "GET /api/file/symbols")
		if !strings.Contains(string(resp.body), "--no-lsp") {
			t.Errorf("%s: got %s, want --no-lsp as the reason", path, resp.body)
		}
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Errorf("a language server started: %v", err)
	}
}
