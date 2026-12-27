package server_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/lsp/lsptest"
	"github.com/jacoelho/rvw/internal/reviewapi"
)

func (f *fixture) definitions(path, side string, line int) reviewapi.Definitions {
	f.t.Helper()
	i := f.session().fileIndex(f.t, path)
	resp := f.do(http.MethodGet, fmt.Sprintf("/api/file/definitions?i=%d&side=%s&line=%d", i, side, line), "")
	f.mustStatus(resp, http.StatusOK, "GET /api/file/definitions")
	var out reviewapi.Definitions
	if err := json.Unmarshal(resp.body, &out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func TestDefinitionsReply(t *testing.T) {
	r := gittest.NewRepo(t)
	r.Write("a.go", "package a\ntype Before string\n")
	r.Commit("base")
	r.Write("a.go", "package a\ntype Shape int\n")
	r.Write("b.go", "package a\n")
	r.Commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	root := r.Git("rev-parse", "--show-toplevel")
	at := func(path string, line int) string {
		return fmt.Sprintf(`{"uri":"file://%s/%s","range":{"start":{"line":%d,"character":0},"end":{"line":%d,"character":1}}}`, root, path, line-1, line-1)
	}
	var found []string
	var implementations []reviewapi.Place
	for line := range 201 {
		found = append(found, at("b.go", line+1))
		implementations = append(implementations, reviewapi.Place{Path: "b.go", Line: line + 1})
	}
	lsptest.Install(t, "gopls", lsptest.Replies(
		`"result":{"contents":{"kind":"plaintext","value":"type Shape int"}}`, `"result":[`+at("a.go", 2)+"]", `"result":[`+strings.Join(found, ",")+"]",
		`"result":{"contents":{"kind":"plaintext","value":"type int"}}`, `"result":[]`, `"error":{"code":0,"message":"int has none"}`))
	want := reviewapi.Definitions{Names: []reviewapi.Definition{
		{Name: "Shape", About: "type Shape int", Definitions: []reviewapi.Place{{Path: "a.go", Line: 2}}, Implementations: implementations[:200], Omitted: 1},
		{Name: "int", About: "type int", NoImplementations: "int has none", Definitions: []reviewapi.Place{}, Implementations: []reviewapi.Place{}},
	}}
	if got := f.definitions("a.go", "new", 2); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := f.definitions("a.go", "old", 2); len(got.Names) == 0 || got.Names[0].Name != "Before" {
		t.Errorf("old side: got %+v, want Before first", got)
	}
	i := strconv.Itoa(f.session().fileIndex(t, "a.go"))
	for _, q := range []string{"side=new&line=0", "side=new", "side=both&line=1", "line=1"} {
		f.mustStatus(f.do(http.MethodGet, "/api/file/definitions?i="+i+"&"+q, ""), http.StatusBadRequest, q)
	}
}

func TestCodeIsOnlyThatOfTheSnapshot(t *testing.T) {
	r := gittest.NewRepo(t)
	r.Write("same.go", "package a\n\nvar X = 1")
	r.Write("big.txt", strings.Repeat("l\n", 20_001))
	r.Write("gone.go", "package a\n")
	r.Commit("base")
	r.Remove("gone.go")
	if err := os.Symlink("same.go", filepath.Join(r.Dir, "link.go")); err != nil {
		t.Fatal(err)
	}
	r.Commit("head")
	r.Write("same.go", "package changed\n")
	r.Write("untracked.go", "package a\n")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	get := func(side, path string) response {
		return f.do(http.MethodGet, "/api/code?"+url.Values{"side": {side}, "path": {path}}.Encode(), "")
	}
	resp := get("new", "same.go")
	f.mustStatus(resp, http.StatusOK, "an unchanged file")
	var code reviewapi.ContextLines
	if err := json.Unmarshal(resp.body, &code); err != nil {
		t.Fatal(err)
	}
	if len(code.Lines) != 3 || code.Lines[2].New != 3 || code.Lines[2].Text != "var X = 1" || !code.Highlighted {
		t.Errorf("got %+v, want the three committed lines with colours", code)
	}
	f.mustStatus(get("old", "gone.go"), http.StatusOK, "a removed file on the old side")
	for path, want := range map[string]int{
		"gone.go": http.StatusNotFound, "untracked.go": http.StatusNotFound, "link.go": http.StatusNotFound,
		"../same.go": http.StatusNotFound, "/etc/hosts": http.StatusNotFound, ".git/config": http.StatusNotFound, "": http.StatusNotFound,
		"big.txt": http.StatusUnprocessableEntity,
	} {
		f.mustStatus(get("new", path), want, path)
	}
	f.mustStatus(get("both", "same.go"), http.StatusBadRequest, "no side")
}

func TestLanguageServersHoldUpNeitherFilesNorRefresh(t *testing.T) {
	for _, question := range []string{"/api/file/definitions?side=new&line=3&i=", "/api/file/symbols?i="} {
		t.Run(question, func(t *testing.T) {
			r := gittest.NewRepo(t)
			r.Write("a.go", "package a\n")
			r.Commit("base")
			r.Write("a.go", "package a\n\nvar F = 1\n")
			r.Commit("head")
			dir := t.TempDir()
			started, release := filepath.Join(dir, "started"), filepath.Join(dir, "release")
			lsptest.Install(t, "gopls", "echo >> "+started+"\nwhile [ ! -e "+release+" ]; do sleep 0.05; done\n")
			f := newFixture(t, r, fixtureOptions{})
			f.serveHandler()
			i := strconv.Itoa(f.session().fileIndex(t, "a.go"))
			send := func(done chan<- error, method, path string) {
				resp, err := f.send(method, path, "")
				if err == nil && resp.status != http.StatusOK {
					err = fmt.Errorf("%s %s: status %d", method, path, resp.status)
				}
				done <- err
			}
			asked := make(chan error, 2)
			for range cap(asked) {
				go send(asked, http.MethodGet, question+i)
			}
			for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				if runs, err := os.ReadFile(started); err == nil && len(runs) >= cap(asked) {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the language servers did not start")
				}
			}
			for _, step := range [][2]string{{http.MethodGet, "/api/file?i=" + i}, {http.MethodPost, "/api/refresh"}} {
				done := make(chan error, 1)
				go send(done, step[0], step[1])
				select {
				case err := <-done:
					if err != nil {
						t.Error(err)
					}
				case err := <-asked:
					t.Fatalf("a question ended before %s: %v", step[1], err)
				case <-time.After(5 * time.Second):
					t.Errorf("%s waits for the language servers", step[1])
				}
			}
			if err := os.WriteFile(release, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			for range cap(asked) {
				if err := <-asked; err != nil {
					t.Error(err)
				}
			}
		})
	}
}
