package server_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/lsp/lsptest"
)

func TestSymbolsReply(t *testing.T) {
	const declared = `[{"name":"run","kind":12,"range":{"start":{"line":1,"character":0},"end":{"line":3,"character":1}},"selectionRange":{"start":{"line":1,"character":3},"end":{"line":1,"character":6}}}]`
	r := gittest.NewRepo(t)
	r.Write("a.rs", "use b::c;\nfn run() {\n    old()\n}\n")
	r.Write("removed.rs", "use b::c;\nfn run() {\n    old()\n}\n")
	r.Write("a.txt", "a\n")
	r.Commit("base")
	r.Remove("removed.rs")
	r.Write("added.rs", "mod entirely::different::path;\nfn run() {\n    nothing_that_the_removed_file_has()\n}\n")
	r.Write("a.rs", "use b::c;\nfn run() {\n    new()\n}\n")
	r.Write("a.txt", "b\n")
	r.Commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	session := f.session()
	lsptest.Install(t, "rust-analyzer", lsptest.Replies(`"result":`+declared))
	for path, want := range map[string]string{
		"a.rs":       `{"entries":[{"old":{"line":2,"first":3},"new":{"line":2,"first":3},"name":"run"}],"omitted":0}`,
		"removed.rs": `{"entries":[{"old":{"line":2,"first":2},"name":"run"}],"omitted":0}`,
		"added.rs":   `{"entries":[{"new":{"line":2,"first":2},"name":"run"}],"omitted":0}`,
		"a.txt":      `"unavailable":"Changed symbols are known only for Go, Rust and TypeScript files."`,
	} {
		resp := f.do(http.MethodGet, "/api/file/symbols?i="+strconv.Itoa(session.fileIndex(t, path)), "")
		f.mustStatus(resp, http.StatusOK, "GET /api/file/symbols")
		if !strings.Contains(string(resp.body), want) {
			t.Errorf("%s: got %s, want %s", path, resp.body, want)
		}
	}
	long := strings.Replace(declared, "run", strings.Repeat("r", 265_000), 1)
	lsptest.Install(t, "rust-analyzer", lsptest.Replies(`"result":`+long))
	resp := f.do(http.MethodGet, "/api/file/symbols?i="+strconv.Itoa(session.fileIndex(t, "a.rs")), "")
	f.mustStatus(resp, http.StatusOK, "GET /api/file/symbols")
	if want := `"omitted":1`; !strings.Contains(string(resp.body), want) {
		t.Errorf("a name over the limit: got %.300s, want %s", resp.body, want)
	}
}

func TestNoLanguageServers(t *testing.T) {
	r := gittest.NewRepo(t)
	r.Write("a.go", "package a\nfunc F() {}\n")
	r.Commit("base")
	r.Write("a.go", "package a\nfunc F() { F() }\n")
	r.Commit("head")
	f := newFixture(t, r, fixtureOptions{noLanguageServers: true})
	f.serveHandler()
	started := filepath.Join(t.TempDir(), "started")
	lsptest.Install(t, "gopls", "touch "+started+"\n")
	resp := f.do(http.MethodGet, "/api/file/symbols?i="+strconv.Itoa(f.session().fileIndex(t, "a.go")), "")
	f.mustStatus(resp, http.StatusOK, "GET /api/file/symbols")
	if !strings.Contains(string(resp.body), "--no-lsp") {
		t.Errorf("symbols: got %s, want --no-lsp as the reason", resp.body)
	}
	if got := f.definitions("a.go", "new", 1); !strings.Contains(got.Unavailable, "--no-lsp") {
		t.Errorf("definitions: got %+v, want --no-lsp as the reason", got)
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Errorf("a language server started: %v", err)
	}
}
