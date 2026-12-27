package symbols_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/lsp/lsptest"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/symbols"
)

func TestDefinitionsAreThoseOfTheReviewedVersion(t *testing.T) {
	lsptest.Installed(t, "gopls")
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
	v := r.review()
	for side, want := range map[source.Side]struct {
		about string
		place symbols.Place
	}{
		source.SideOld: {"func Moved(n int) int", symbols.Place{Path: "a.go", Line: 3}},
		source.SideNew: {"func Moved(s string) string", symbols.Place{Path: "b.go", Line: 4}},
	} {
		found := v.definitions("use.go", side, 3)
		i := slices.IndexFunc(found.Names, func(d symbols.Definition) bool { return d.Name == "Moved" })
		if i < 0 {
			t.Errorf("%s side: Moved is not in %+v", side, found)
			continue
		}
		if got := found.Names[i]; !slices.Equal(got.Definitions, []symbols.Place{want.place}) || !strings.Contains(got.About, want.about) {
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
	v := r.review()
	root := r.git("rev-parse", "--show-toplevel")
	at := func(path string, line int) string {
		return fmt.Sprintf(`{"uri":"file://%s","range":{"start":{"line":%d,"character":0},"end":{"line":%d,"character":1}}}`, path, line-1, line-1)
	}
	places := slices.Repeat([]string{at("/dependency/x.go", 1)}, 300)
	for line := range 201 {
		places = append(places, at(root+"/b.go", line+1))
	}
	places = append(places, at(root+"/untracked.go", 1), at(root+"/a.go", 2))
	lsptest.Install(t, "gopls", lsptest.Replies(
		`"result":{"contents":{"kind":"plaintext","value":"type Shape int"}}`,
		`"result":[`+at(root+"/a.go", 2)+","+at(root+"/untracked.go", 1)+"]",
		`"result":[`+strings.Join(places, ",")+"]",
		`"result":{"contents":{"kind":"plaintext","value":"`+strings.Repeat("i", 5000)+`"}}`,
		`"result":[`+at("/dependency/x.go", 1)+"]",
		`"error":{"code":0,"message":"int has none"}`,
		`"result":{"contents":{"kind":"plaintext","value":"type Shape int // size=8"}}`,
		`"result":[`+at(root+"/a.go", 2)+"]",
		`"result":[]`,
	))

	found := v.definitions("a.go", source.SideNew, 2)
	if len(found.Names) != 2 {
		t.Fatalf("got %+v, want Shape once and int, without the blank name and the comment", found)
	}
	shape, integer := found.Names[0], found.Names[1]
	if want := []symbols.Place{{Path: "a.go", Line: 2}}; shape.Name != "Shape" || !slices.Equal(shape.Definitions, want) {
		t.Errorf("got %s at %v, want Shape at %v", shape.Name, shape.Definitions, want)
	}
	if n := len(shape.Implementations); n != 200 || shape.Implementations[0] != (symbols.Place{Path: "b.go", Line: 1}) || shape.Omitted != 1 {
		t.Errorf("got %d implementations and %d omitted, want the 200 first of b.go and 1", n, shape.Omitted)
	}
	if integer.About != strings.Repeat("i", 4096)+"…" || len(integer.Definitions) != 0 || integer.NoImplementations != "int has none" {
		t.Errorf("got %+v, want the first 4096 bytes of the text of a name outside the repository, and the server's refusal", integer)
	}
}

func TestDefinitionsOnTheOldSideOfARename(t *testing.T) {
	r := newTestRepo(t)
	r.write("from.go", "package a\n\nvar X = Before\n"+strings.Repeat("// same\n", 20))
	r.commit("base")
	r.git("mv", "from.go", "to.go")
	r.write("to.go", "package a\n\nvar X = After\n"+strings.Repeat("// same\n", 20))
	r.commit("head")
	v := r.review()
	about := `"result":{"contents":{"kind":"plaintext","value":"var"}}`
	lsptest.Install(t, "gopls", lsptest.Replies(about, `"result":[]`, `"result":[]`, about, `"result":[]`, `"result":[]`))
	if got := v.definitions("to.go", source.SideOld, 3); len(got.Names) != 2 || got.Names[1].Name != "Before" {
		t.Errorf("got %+v, want X and Before", got)
	}
}

func TestDefinitionsOfTheFirstNamesOfALongLine(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.go", "package a\n")
	r.commit("base")
	names := make([]string, 41)
	var bodies []string
	for i := range names {
		names[i] = fmt.Sprintf("v%d", i+1)
		bodies = append(bodies, `"result":{"contents":{"kind":"plaintext","value":"var"}}`, `"result":[]`, `"result":[]`)
	}
	r.write("a.go", "package a\n"+strings.Join(names, ", ")+"\n")
	r.commit("head")
	v := r.review()
	lsptest.Install(t, "gopls", lsptest.Replies(bodies...))
	if got := v.definitions("a.go", source.SideNew, 2); len(got.Names) != 40 || got.Names[39].Name != "v40" {
		t.Errorf("got %d names, %q; want the first 40", len(got.Names), got.Unavailable)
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
	v := r.review()
	started := filepath.Join(t.TempDir(), "started")
	lsptest.Install(t, "gopls", "touch "+started+"\n")
	for name, tc := range map[string]struct {
		path, want string
		line       int
	}{
		"another language": {path: "a.txt", line: 1, want: "only for Go, Rust and TypeScript"},
		"a comment":        {path: "a.go", line: 3, want: "no names"},
		"after the end":    {path: "a.go", line: 90, want: "no names"},
	} {
		if got := v.definitions(tc.path, source.SideNew, tc.line); !strings.Contains(got.Unavailable, tc.want) || len(got.Names) > 0 {
			t.Errorf("%s: got %+v, want the reason %q", name, got, tc.want)
		}
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Errorf("a language server started: %v", err)
	}
}

func TestDefinitionsInJavaScriptAreThoseOfTheReviewedVersion(t *testing.T) {
	lsptest.Installed(t, "tsc")
	r := newTestRepo(t)
	r.write("tsconfig.json", "{\"compilerOptions\":{\"allowJs\":true}}\n")
	r.write("helper.js", "export function helper() { return 1 }\n")
	r.write("use.ts", "\n")
	r.commit("base")
	r.write("use.ts", "import { helper } from './helper.js'\nhelper()\n")
	r.commit("head")
	r.write("helper.js", "\n\n\nexport function helper() { return 1 }\n")
	v := r.review()
	found := v.definitions("use.ts", source.SideNew, 2)
	if want := []symbols.Place{{Path: "helper.js", Line: 1}}; len(found.Names) != 1 || !slices.Equal(found.Names[0].Definitions, want) {
		t.Errorf("got %+v, want helper at %v", found, want)
	}
}

func TestDefinitionsOfNamesSpelledLikeKeywords(t *testing.T) {
	lsptest.Installed(t, "tsc")
	r := newTestRepo(t)
	r.write("tsconfig.json", "{}\n")
	r.write("a.ts", "\n")
	r.commit("base")
	r.write("a.ts", "function f(type: string, from: string) {\n  return type === `${from}`\n}\nexport type U = 1\n")
	r.commit("head")
	v := r.review()
	for line, want := range map[int][]string{2: {"type", "from"}, 4: {"U"}} {
		found := v.definitions("a.ts", source.SideNew, line)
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
	v := r.review()
	lsptest.Install(t, "gopls", "")
	if got := v.definitions("a.go", source.SideNew, 3); !strings.Contains(got.Unavailable, "5001 files") {
		t.Errorf("got %+v, want how many files differ", got)
	}
}
