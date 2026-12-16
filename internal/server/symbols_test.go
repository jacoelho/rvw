package server_test

import (
	"encoding/json/jsontext"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestFileSymbols(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	r.write("removed.go", "package old\nfunc F(){}\n")
	r.write("from.go", "package from\nfunc X(){}\n")
	r.write("to.txt", "package to\nfunc Y(){}\n")
	r.write("bad.go", "package p\nfunc F(){}\n")
	r.write("huge.go", "package huge\n"+strings.Repeat("\n", 19999)+"func Big(){}\n")
	r.commit("base")
	r.remove("removed.go")
	r.git("mv", "from.go", "from.txt")
	r.git("mv", "to.txt", "to.go")
	r.write("added.go", "package new\nfunc G(){}\n")
	r.write("bad.go", "package !\n")
	r.write("huge.go", "package huge\n"+strings.Repeat("\n", 19999)+"func Bigger(){}\n")
	r.write("node_modules/vendor.go", "package v\n")
	r.write("text.txt", "package t\n")
	r.write("bin.go", "\x00")
	if err := os.Symlink("bad.go", filepath.Join(r.dir, "link.go")); err != nil {
		t.Fatal(err)
	}
	r.write("names.go", "package p\nvar "+strings.Repeat("X", 265000)+" = 1\nvar After = 2\n")
	r.commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	session := f.session()
	for _, tc := range []struct {
		path, reason, name, side string
		omitted                  int
	}{
		{path: "removed.go", name: "F", side: "old"},
		{path: "added.go", name: "G", side: "new"},
		{path: "from.txt", reason: "rename"},
		{path: "to.go", reason: "rename"},
		{path: "bad.go", reason: "new side: line 1"},
		{path: "bin.go", reason: "text diff"},
		{path: "link.go", reason: "regular"},
		{path: "huge.go", reason: "20,000"},
		{path: "names.go", name: "After", side: "new", omitted: 1},
		{path: "node_modules/vendor.go"},
		{path: "text.txt"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			resp := f.do(http.MethodGet, "/api/file?i="+strconv.Itoa(session.fileIndex(t, tc.path)), "")
			f.mustStatus(resp, http.StatusOK, "GET /api/file")
			var body struct {
				Symbols jsontext.Value `json:"symbols"`
			}
			decode(t, resp.body, &body)
			if len(body.Symbols) > 256<<10 {
				t.Fatalf("outline is %d bytes", len(body.Symbols))
			}
			if tc.reason == "" && tc.name == "" {
				if body.Symbols != nil {
					t.Fatal("unexpected outline")
				}
				return
			}
			var outline struct {
				Unavailable string `json:"unavailable"`
				Entries     []struct {
					Name string    `json:"name"`
					Old  *struct{} `json:"old"`
					New  *struct{} `json:"new"`
				} `json:"entries"`
				Omitted int `json:"omitted"`
			}
			decode(t, body.Symbols, &outline)
			if tc.reason != "" {
				if !strings.Contains(outline.Unavailable, tc.reason) || len(outline.Entries) != 0 {
					t.Fatalf("want unavailable with %q, got %.200s", tc.reason, body.Symbols)
				}
				return
			}
			if outline.Omitted != tc.omitted || len(outline.Entries) != 1 {
				t.Fatalf("want one result with %d omitted, got %.200s", tc.omitted, body.Symbols)
			}
			only := outline.Entries[0]
			if only.Name != tc.name || (only.Old != nil) != (tc.side == "old") || (only.New != nil) != (tc.side == "new") {
				t.Fatalf("want %s on %s, got %.200s", tc.name, tc.side, body.Symbols)
			}
		})
	}
}
