package lsp_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/lsp"
	"github.com/jacoelho/rvw/internal/lsp/lsptest"
)

// worktree writes files into a directory whose path has no symbolic link, as Git gives it.
func worktree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range files {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func contents(t *testing.T, dir string) string {
	t.Helper()
	var out strings.Builder
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		out.WriteString(path + "\n" + string(data) + "\n")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// The disk has the declarations on other lines and in a file that the reviewed version lacks, so an answer from
// the disk is a wrong one.
func TestNamesAreThoseOfTheGivenText(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		disk      map[string]string
		documents []lsp.Document
		file      lsp.Document
		name      string
		about     string
		want      lsp.Name
	}{
		"Go": {
			disk: map[string]string{
				"mod a/go.mod":   "module example.com/a\n\ngo 1.24\n",
				"mod a/shape.go": "package a\n",
				"mod a/moved.go": "package a\n\n\n\ntype Shape interface{ Area(string) int }\n",
				"mod a/use.go":   "package a\n",
			},
			documents: []lsp.Document{
				{Path: "mod a/shape.go", Text: []byte("package a\n\n// Shape has an area.\ntype Shape interface{ Area() int }\n\ntype Square struct{}\n\nfunc (Square) Area() int { return 1 }\n")},
				{Path: "mod a/moved.go"},
			},
			file: lsp.Document{Path: "mod a/use.go", Text: []byte("package a\n\nvar é, 𝒳 Shape\n")},
			name: "Shape", about: "Shape has an area.",
			want: lsp.Name{Definitions: []lsp.Place{{Path: "mod a/shape.go", Line: 4}}, Implementations: []lsp.Place{{Path: "mod a/shape.go", Line: 6}}},
		},
		"Rust": {
			disk: map[string]string{
				"Cargo.toml":   "[package]\nname = \"a\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
				"src/lib.rs":   "mod shape;\n",
				"src/shape.rs": "\n\n\n\npub trait Shape {}\n",
			},
			documents: []lsp.Document{{Path: "src/shape.rs", Text: []byte("/// Has an area.\npub trait Shape {}\npub struct Square;\nimpl Shape for Square {}\n")}},
			file:      lsp.Document{Path: "src/lib.rs", Text: []byte("mod shape;\nfn f(_é: &dyn shape::Shape) {}\n")},
			name:      "Shape", about: "Has an area.",
			want: lsp.Name{Definitions: []lsp.Place{{Path: "src/shape.rs", Line: 2}}, Implementations: []lsp.Place{{Path: "src/shape.rs", Line: 4}}},
		},
		"TypeScript": {
			disk: map[string]string{
				"tsconfig.json": "{}\n",
				"shape.ts":      "\n\n\nexport interface Shape { a: string }\n",
				"use.tsx":       "\n",
			},
			documents: []lsp.Document{{Path: "shape.ts", Text: []byte("/** Has an area. */\nexport interface Shape { a: number }\nexport class Square implements Shape { a = 1 }\n")}},
			file:      lsp.Document{Path: "use.tsx", Text: []byte("import type { Shape } from './shape'\nconst é = 1, x: Shape = { a: 1 }\n")},
			name:      "Shape =", about: "Has an area.",
			want: lsp.Name{Definitions: []lsp.Place{{Path: "shape.ts", Line: 2}}, Implementations: []lsp.Place{{Path: "shape.ts", Line: 3}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, _ := lsp.For(language.Of(tc.file.Path))
			lsptest.Installed(t, server.Name())
			dir := worktree(t, tc.disk)
			before := contents(t, dir)
			found, _, err := server.Names(t.Context(), dir, tc.documents, tc.file, []int{strings.LastIndex(string(tc.file.Text), tc.name)})
			if err != nil || len(found) != 1 {
				t.Fatalf("found %+v, %v", found, err)
			}
			got := found[0]
			for _, p := range tc.want.Implementations {
				if !slices.Contains(got.Implementations, p) {
					t.Errorf("implementations %v, want %v among them", got.Implementations, p)
				}
			}
			if !slices.Equal(got.Definitions, tc.want.Definitions) || !strings.Contains(got.About, tc.about) {
				t.Errorf("definitions %v with %q, want %v with %q", got.Definitions, got.About, tc.want.Definitions, tc.about)
			}
			if after := contents(t, dir); after != before {
				t.Errorf("the worktree changed from\n%s\nto\n%s", before, after)
			}
		})
	}
}

func TestRefusedImplementationsLeaveTheDefinition(t *testing.T) {
	t.Parallel()
	server, _ := lsp.For(language.Go)
	lsptest.Installed(t, server.Name())
	dir := worktree(t, map[string]string{"go.mod": "module example.com/a\n\ngo 1.24\n", "a.go": "package a\n"})
	const text = "package a\n\nvar one = 1\n\nvar two = one\n"
	found, _, err := server.Names(t.Context(), dir, nil, lsp.Document{Path: "a.go", Text: []byte(text)}, []int{strings.LastIndex(text, "one")})
	if err != nil {
		t.Fatal(err)
	}
	if want := []lsp.Place{{Path: "a.go", Line: 3}}; !slices.Equal(found[0].Definitions, want) || found[0].Refusal == "" {
		t.Errorf("found %+v, want the definition on line 3 and why there are no implementations", found[0])
	}
}

func TestServerThatWritesBeforeItReads(t *testing.T) {
	server := fake(t, lsptest.Reply+`reply '{"id":1,"result":{"capabilities":{}}}'
long=$(printf '%0100000d' 0)
for _ in 1 2 3 4; do reply '{"method":"window/logMessage","params":{"message":"'$long'"}}'; done
reply '{"method":"experimental/serverStatus","params":{"health":"ok","quiescent":true}}'
head -c 1000000 >/dev/null
reply '{"id":2,"result":{"contents":{"kind":"plaintext","value":"fn a()"}}}'
reply '{"id":3,"result":null}'
reply '{"id":4,"result":null}'
exec cat >/dev/null
`)
	documents := []lsp.Document{{Path: "b.rs", Text: []byte(strings.Repeat("// b\n", 200_000))}}
	found, _, err := server.Names(t.Context(), t.TempDir(), documents, lsp.Document{Path: "a.rs", Text: []byte("fn a() {}")}, []int{3})
	if err != nil || found[0].About != "fn a()" {
		t.Fatalf("found %+v, %v", found, err)
	}
}

func TestProjectThatDoesNotLoad(t *testing.T) {
	server := fake(t, lsptest.Reply+`reply '{"id":1,"result":{"capabilities":{}}}'
reply '{"method":"experimental/serverStatus","params":{"health":"ok","quiescent":false}}'
reply '{"method":"experimental/serverStatus","params":{"health":"error","quiescent":true,"message":"no Cargo.lock\nmore"}}'
reply '{"id":2,"result":null}'
reply '{"id":3,"result":[]}'
reply '{"id":4,"result":null}'
exec cat >/dev/null
`)
	_, _, err := server.Names(t.Context(), t.TempDir(), nil, lsp.Document{Path: "a.rs", Text: []byte("fn a() {}")}, []int{3})
	if err == nil || err.Error() != "rust-analyzer: no Cargo.lock" {
		t.Fatalf("error %v, want the server's problem with the project", err)
	}
}

func TestRefusedNamesGiveTheReason(t *testing.T) {
	server := fake(t, lsptest.Reply+`reply '{"id":1,"result":{"capabilities":{}}}'
reply '{"method":"experimental/serverStatus","params":{"health":"ok","quiescent":true}}'
reply '{"id":2,"error":{"code":0,"message":"no package for a.rs"}}'
reply '{"id":3,"error":{"code":0,"message":"no package for a.rs"}}'
reply '{"id":4,"error":{"code":0,"message":"no package for a.rs"}}'
exec cat >/dev/null
`)
	_, _, err := server.Names(t.Context(), t.TempDir(), nil, lsp.Document{Path: "a.rs", Text: []byte("fn a() {}")}, []int{3})
	if err == nil || !strings.Contains(err.Error(), "no package for a.rs") {
		t.Fatalf("error %v, want the server's reason", err)
	}
}

func TestInvalidOtherDocumentLeavesTheAnswer(t *testing.T) {
	t.Parallel()
	server, _ := lsp.For(language.Go)
	lsptest.Installed(t, server.Name())
	dir := worktree(t, map[string]string{"go.mod": "module example.com/a\n\ngo 1.24\n", "a.go": "package a\n", "b.go": "package a\n"})
	const text = "package a\n\nvar two = One\n"
	documents := []lsp.Document{{Path: "b.go", Text: []byte("package a\n\n// caf\xe9\nvar One = 1\n")}}
	found, _, err := server.Names(t.Context(), dir, documents, lsp.Document{Path: "a.go", Text: []byte(text)}, []int{strings.Index(text, "One")})
	if err != nil {
		t.Fatal(err)
	}
	if want := []lsp.Place{{Path: "b.go", Line: 4}}; !slices.Equal(found[0].Definitions, want) {
		t.Errorf("found %+v, want %v", found[0], want)
	}
}

func TestProjectThatLoadsInPart(t *testing.T) {
	server := fake(t, lsptest.Reply+`reply '{"id":1,"result":{"capabilities":{}}}'
reply '{"method":"experimental/serverStatus","params":{"health":"error","quiescent":true,"message":"no Cargo.lock\nmore"}}'
reply '{"id":2,"result":{"contents":{"kind":"plaintext","value":"fn a()"}}}'
reply '{"id":3,"result":[]}'
reply '{"id":4,"result":[]}'
exec cat >/dev/null
`)
	found, problem, err := server.Names(t.Context(), t.TempDir(), nil, lsp.Document{Path: "a.rs", Text: []byte("fn a() {}")}, []int{3})
	if err != nil || found[0].About != "fn a()" || problem != "no Cargo.lock" {
		t.Fatalf("found %+v with problem %q, %v; want the answer and the problem", found, problem, err)
	}
}
