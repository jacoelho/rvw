package server_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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

func installed(t *testing.T, program string) {
	t.Helper()
	if _, err := exec.LookPath(program); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
}

func TestDefinitionsAreThoseOfTheReviewedVersion(t *testing.T) {
	installed(t, "gopls")
	r := newTestRepo(t)
	r.write("go.mod", "module example.com/a\n\ngo 1.24\n")
	r.write("a.go", "package a\n\nfunc Moved(n int) int { return n }\n")
	r.write("use.go", "package a\n\nvar V = Moved(1)\n")
	r.commit("base")
	r.write("a.go", "package a\n")
	r.write("b.go", "package a\n\n\nfunc Moved(s string) string { return s }\n")
	r.write("use.go", "package a\n\nvar V = Moved(\"1\")\n")
	r.commit("head")
	r.remove("b.go")
	r.write("c.go", "package a\n\n\n\nfunc Moved(b bool) bool { return b }\n")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	for side, want := range map[string]struct {
		about string
		place reviewapi.Place
	}{
		"old": {"func Moved(n int) int", reviewapi.Place{Path: "a.go", Line: 3}},
		"new": {"func Moved(s string) string", reviewapi.Place{Path: "b.go", Line: 4}},
	} {
		found := f.definitions("use.go", side, 3)
		i := slices.IndexFunc(found.Names, func(d reviewapi.Definition) bool { return d.Name == "Moved" })
		if i < 0 {
			t.Errorf("%s side: Moved is not in %+v", side, found)
			continue
		}
		if got := found.Names[i]; !slices.Equal(got.Definitions, []reviewapi.Place{want.place}) || !strings.Contains(got.About, want.about) {
			t.Errorf("%s side: got %+v, want %v with %q", side, got, want.place, want.about)
		}
	}
}

func TestDefinitionsKeepOnlyReviewedPlaces(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.go", "package a\n")
	r.commit("base")
	r.write("a.go", "package a\ntype Shape[_ int] Shape // Shape\n")
	r.write("b.go", "package a\n")
	r.commit("head")
	r.write("untracked.go", "package a\n")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	root := r.git("rev-parse", "--show-toplevel")
	at := func(path string, line int) string {
		return fmt.Sprintf(`{"uri":"file://%s","range":{"start":{"line":%d,"character":0},"end":{"line":%d,"character":1}}}`, path, line-1, line-1)
	}
	places := slices.Repeat([]string{at("/dependency/x.go", 1)}, 300)
	for line := range 201 {
		places = append(places, at(root+"/b.go", line+1))
	}
	places = append(places, at(root+"/untracked.go", 1), at(root+"/a.go", 2))
	bin := t.TempDir()
	reply := func(id int, body string) string { return fmt.Sprintf("reply '{\"id\":%d,%s}'\n", id, body) }
	script := "#!/bin/bash\nreply() { printf 'Content-Length: %d\\r\\n\\r\\n%s' \"${#1}\" \"$1\"; }\n" +
		reply(1, `"result":{"capabilities":{"positionEncoding":"utf-8"}}`) +
		reply(2, `"result":{"contents":{"kind":"plaintext","value":"type Shape int"}}`) +
		reply(3, `"result":[`+at(root+"/a.go", 2)+","+at(root+"/untracked.go", 1)+"]") +
		reply(4, `"result":[`+strings.Join(places, ",")+"]") +
		reply(5, `"result":{"contents":{"kind":"plaintext","value":"type int"}}`) +
		reply(6, `"result":[`+at("/dependency/x.go", 1)+"]") +
		reply(7, `"error":{"code":0,"message":"int has none"}`) +
		reply(8, `"result":{"contents":{"kind":"plaintext","value":"type Shape int // size=8"}}`) +
		reply(9, `"result":[`+at(root+"/a.go", 2)+"]") +
		reply(10, `"result":[]`) +
		"cat >/dev/null\n"
	if err := os.WriteFile(filepath.Join(bin, "gopls"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")

	found := f.definitions("a.go", "new", 2)
	if len(found.Names) != 2 {
		t.Fatalf("got %+v, want Shape once and int, without the blank name and the comment", found)
	}
	shape, integer := found.Names[0], found.Names[1]
	if want := []reviewapi.Place{{Path: "a.go", Line: 2}}; shape.Name != "Shape" || !slices.Equal(shape.Definitions, want) {
		t.Errorf("got %s at %v, want Shape at %v", shape.Name, shape.Definitions, want)
	}
	if n := len(shape.Implementations); n != 200 || shape.Implementations[0] != (reviewapi.Place{Path: "b.go", Line: 1}) || shape.Omitted != 1 {
		t.Errorf("got %d implementations and %d omitted, want the 200 first of b.go and 1", n, shape.Omitted)
	}
	if integer.About != "type int" || len(integer.Definitions) != 0 || integer.NoImplementations != "int has none" {
		t.Errorf("got %+v, want the text of a name outside the repository, and the server's refusal", integer)
	}
}

func TestDefinitionsNotAvailable(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.go", "package a\n")
	r.write("a.txt", "a\n")
	r.commit("base")
	r.write("a.go", "package a\n\n// F\nvar F = 1\n")
	r.write("a.txt", "b\n")
	r.commit("head")
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	if err := os.WriteFile(filepath.Join(bin, "gopls"), []byte("#!/bin/bash\ntouch "+started+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	for name, tc := range map[string]struct {
		path, want string
		line       int
		off        bool
	}{
		"turned off":       {path: "a.go", line: 4, off: true, want: "--no-lsp"},
		"another language": {path: "a.txt", line: 1, want: "only for Go, Rust and TypeScript"},
		"a comment":        {path: "a.go", line: 3, want: "no names"},
		"after the end":    {path: "a.go", line: 90, want: "no names"},
	} {
		f := newFixture(t, r, fixtureOptions{noLanguageServers: tc.off})
		f.serveHandler()
		if got := f.definitions(tc.path, "new", tc.line); !strings.Contains(got.Unavailable, tc.want) || len(got.Names) > 0 {
			t.Errorf("%s: got %+v, want the reason %q", name, got, tc.want)
		}
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Errorf("a language server started: %v", err)
	}
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	for _, q := range []string{"side=new&line=0", "side=new", "side=both&line=1", "line=1"} {
		i := strconv.Itoa(f.session().fileIndex(t, "a.go"))
		f.mustStatus(f.do(http.MethodGet, "/api/file/definitions?i="+i+"&"+q, ""), http.StatusBadRequest, q)
	}
}

func TestCodeIsOnlyThatOfTheSnapshot(t *testing.T) {
	r := newTestRepo(t)
	r.write("same.go", "package a\n\nvar X = 1")
	r.write("big.txt", strings.Repeat("l\n", 20_001))
	r.write("gone.go", "package a\n")
	r.commit("base")
	r.remove("gone.go")
	if err := os.Symlink("same.go", filepath.Join(r.dir, "link.go")); err != nil {
		t.Fatal(err)
	}
	r.commit("head")
	r.write("same.go", "package changed\n")
	r.write("untracked.go", "package a\n")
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
			r := newTestRepo(t)
			r.write("a.go", "package a\n")
			r.commit("base")
			r.write("a.go", "package a\n\nvar F = 1\n")
			r.commit("head")
			bin := t.TempDir()
			started, release := filepath.Join(bin, "started"), filepath.Join(bin, "release")
			script := "#!/bin/bash\necho >> " + started + "\nwhile [ ! -e " + release + " ]; do sleep 0.05; done\n"
			if err := os.WriteFile(filepath.Join(bin, "gopls"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":/usr/bin:/bin")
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

func TestDefinitionsInJavaScriptAreThoseOfTheReviewedVersion(t *testing.T) {
	installed(t, "tsc")
	r := newTestRepo(t)
	r.write("tsconfig.json", "{\"compilerOptions\":{\"allowJs\":true}}\n")
	r.write("helper.js", "export function helper() { return 1 }\n")
	r.write("use.ts", "\n")
	r.commit("base")
	r.write("use.ts", "import { helper } from './helper.js'\nhelper()\n")
	r.commit("head")
	r.write("helper.js", "\n\n\nexport function helper() { return 1 }\n")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	found := f.definitions("use.ts", "new", 2)
	if want := []reviewapi.Place{{Path: "helper.js", Line: 1}}; len(found.Names) != 1 || !slices.Equal(found.Names[0].Definitions, want) {
		t.Errorf("got %+v, want helper at %v", found, want)
	}
}

func TestDefinitionsOfNamesSpelledLikeKeywords(t *testing.T) {
	installed(t, "tsc")
	r := newTestRepo(t)
	r.write("tsconfig.json", "{}\n")
	r.write("a.ts", "\n")
	r.commit("base")
	r.write("a.ts", "function f(type: string, from: string) {\n  return type === `${from}`\n}\nexport type U = 1\n")
	r.commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	for line, want := range map[int][]string{2: {"type", "from"}, 4: {"U"}} {
		found := f.definitions("a.ts", "new", line)
		var got []string
		for _, d := range found.Names {
			got = append(got, d.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("line %d: got %q in %+v, want %q", line, got, found, want)
		}
	}
}

func TestDefinitionsRefuseTooManyDifferingFiles(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.go", "package a\n")
	r.commit("base")
	r.write("a.go", "package a\n\nvar F = 1\n")
	r.commit("head")
	for i := range 5001 {
		r.write(fmt.Sprintf("x%d.go", i), "")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gopls"), []byte("#!/bin/bash\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	f := newFixture(t, r, fixtureOptions{})
	f.serveHandler()
	if got := f.definitions("a.go", "new", 3); !strings.Contains(got.Unavailable, "5001 files") {
		t.Errorf("got %+v, want how many files differ", got)
	}
}
