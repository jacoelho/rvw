package lsp_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/lsp"
	"github.com/jacoelho/rvw/internal/outline"
)

// installed skips the test when the server is missing outside CI.
func installed(t *testing.T, server lsp.Server) {
	t.Helper()
	if _, err := exec.LookPath(server.Name()); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
}

func compare(t *testing.T, id language.ID, old, head string) []outline.Change {
	t.Helper()
	server, ok := lsp.For(id)
	if !ok {
		t.Fatalf("no server for %v", id)
	}
	installed(t, server)
	parse := func(data []byte) ([]outline.Symbol, error) { return server.Symbols(t.Context(), data) }
	diff, err := outline.Compare(t.Context(), outline.Side{Parse: parse, Data: []byte(old)}, outline.Side{Parse: parse, Data: []byte(head)})
	if err != nil {
		t.Fatal(err)
	}
	return diff.Changes
}

func names(changes []outline.Change) []string {
	var out []string
	for _, c := range changes {
		sides := " old"
		if c.Old != nil && c.New != nil {
			sides = " both"
		} else if c.New != nil {
			sides = " new"
		}
		out = append(out, c.Name+sides)
	}
	return out
}

func TestRustDeclarations(t *testing.T) {
	t.Parallel()
	const old = `use a::b;

pub struct A { x: u32 }

#[cfg(unix)]
impl A {
    /// Opens é.
    pub fn open(&self) -> u32 { 1 }
    fn same(&self) {}
}

#[cfg(windows)]
impl A {
    pub fn open(&self) -> u32 { 1 }
}

enum E { One }
`
	head := strings.NewReplacer("use a::b", "use a::c", "é.\n    pub fn open(&self) -> u32 { 1 }", "é.\n    pub fn open(&self) -> u32 { 2 }", "One", "Two").Replace(old)
	changes := compare(t, language.Rust, old, head)
	if got, want := names(changes), []string{"impl A::open both", "E both"}; !slices.Equal(got, want) {
		t.Fatalf("changes %q, want %q", got, want)
	}
	if at := changes[0].New; at.Line != 8 || !slices.Equal(at.Look, []outline.Span{{Start: 7, End: 8}}) {
		t.Errorf("open is at %+v, want its name on line 8 and its source on lines 7 to 8", at)
	}
}

func TestGoDeclarations(t *testing.T) {
	t.Parallel()
	const old = `//go:build special

package main

import "a"

//line elsewhere.go:500

/* π */ type 世界 struct{ s string }

func (p *Parser[T]) Read(v T) { println("é𝄞", 1) }
func (b Buffer) Read()        {}

var 𝒳, C = pair()

const (
	N = 10
	M = 1
)

type Reader interface {
	Read()
	Close() error
}

func init() { a() }
func init() { b() }
`
	head := strings.NewReplacer(`"a"\n`, "\"b\"\n", "s string", "s int", `𝄞", 1`, `𝄞", 2`, "pair()", "tuple()", "N = 10", "N = 11", "Close() error", "Close()", "b() }", "c() }").Replace(old)
	want := []string{"世界 both", "(*Parser[T]).Read both", "𝒳 both", "C both", "N both", "Reader.Close both", "init old", "init new"}
	for _, eol := range []string{"\n", "\r\n"} {
		changes := compare(t, language.Go, strings.ReplaceAll(old, "\n", eol), strings.ReplaceAll(head, "\n", eol))
		if got := names(changes); !slices.Equal(got, want) {
			t.Fatalf("with %q: changes %q, want %q", eol, got, want)
		}
		if at := changes[1].New; at.Line != 11 || !slices.Equal(at.Look, []outline.Span{{Start: 11, End: 11}}) {
			t.Errorf("with %q: Read is at %+v, want line 11", eol, at)
		}
	}
}

func TestTypeScriptDeclarations(t *testing.T) {
	t.Parallel()
	const old = `import a from 'a'
export function f(): { a: string } {
  return { a: 'é' }
}
export class C {
  one() { return 1 }
  two() { return 2 }
}
export const g = () => <p>it's fine</p>
`
	head := strings.NewReplacer("'a'\n", "'b'\n", "'é'", "'è'", "return 2", "return 3", "fine", "good").Replace(old)
	if got, want := names(compare(t, language.TSX, old, head)), []string{"f both", "C.two both", "g both"}; !slices.Equal(got, want) {
		t.Fatalf("changes %q, want %q", got, want)
	}
}

func TestBrokenSourceStillHasDeclarations(t *testing.T) {
	t.Parallel()
	got := names(compare(t, language.Rust, "fn a() {}\nfn b() {}\n", "fn a() { let x = ; }\nfn b() {}\n"))
	if !slices.Equal(got, []string{"a both"}) {
		t.Fatalf("changes %q, want the edited function", got)
	}
}

// fake installs a script as rust-analyzer.
func fake(t *testing.T, script string) lsp.Server {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "rust-analyzer"), []byte("#!/bin/bash\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	server, _ := lsp.For(language.Rust)
	return server
}

func TestProgramWithoutTheProtocol(t *testing.T) {
	server := fake(t, "echo \"error: Unknown option '--lsp'.\"; echo 'component is missing' >&2; exit 1\n")
	_, err := server.Symbols(t.Context(), []byte("fn a() {}"))
	if err == nil || !strings.Contains(err.Error(), "rust-analyzer is not on PATH; the program found there says: component is missing") {
		t.Fatalf("error %v, want what is needed and the program's reason", err)
	}
}

func TestRangesOutsideTheFile(t *testing.T) {
	server := fake(t, `reply() { printf 'Content-Length: %d\r\n\r\n%s' "${#1}" "$1"; }
reply '{"id":1,"result":{"capabilities":{"positionEncoding":"utf-8"}}}'
reply '{"id":2,"result":[{"name":"a","kind":12,"range":{"start":{"line":0,"character":0},"end":{"line":9,"character":1}},"selectionRange":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}}}]}'
cat >/dev/null
`)
	if _, err := server.Symbols(t.Context(), []byte("fn a() {}")); err == nil || !strings.Contains(err.Error(), "not in the file") {
		t.Fatalf("error %v, want the range refused", err)
	}
}

func TestCancellationStopsTheServer(t *testing.T) {
	server := fake(t, "sleep 60 & wait\n")
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)
	started := time.Now()
	if _, err := server.Symbols(ctx, []byte("fn a() {}")); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want the cancellation", err)
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Fatalf("the server ran on for %s after the cancellation", took)
	}
}

func TestWhichDeclarationsChanged(t *testing.T) {
	t.Parallel()
	const class = "class C {\n  get v() { return 1 }\n  set v(x) {}\n}\n"
	for _, tc := range []struct {
		name      string
		old, head string
		want      []string
		id        language.ID
	}{
		{"export removed", "export const x = 1\nlet y = 2\n", "const x = 1\nconst y = 2\n", []string{"x both", "y both"}, language.TypeScript},
		{"destructured value", "const { d, e } = f()\n", "const { d, e } = g()\n", []string{"d both", "e both"}, language.TypeScript},
		{"one of two variables", "let a = 1, b = 2\n", "let a = 1, b = 3\n", []string{"b both"}, language.TypeScript},
		{"import and export lists", "import a from 'a'\nconst d = 1, e = 2\nexport { d }\n", "import a, { b } from 'a'\nimport * as c from 'c'\nconst d = 1, e = 2\nexport { e }\n", nil, language.TypeScript},
		{"class line above accessors", class, strings.Replace(class, "class C", "class C extends B", 1), []string{"C both"}, language.TypeScript},
		{"interface gains a member", "interface I {\n  a: string\n}\n", "interface I {\n  a: string\n  b: string\n}\n", []string{"I.b new"}, language.TypeScript},
		{"impl gains a method", "impl A {\n    fn a() {}\n}\n", "impl A {\n    fn a() {}\n\n    fn b() {}\n}\n", []string{"impl A::b new"}, language.Rust},
		{"empty impl gains a method", "impl A {}\n", "impl A {\n    fn a() {}\n}\n", []string{"impl A::a new"}, language.Rust},
		{"attribute on one of two impls", "impl A {\n    fn f() {}\n}\nimpl A {\n    fn f() {}\n}\n", "#[cfg(unix)]\nimpl A {\n    fn f() {}\n}\nimpl A {\n    fn f() {}\n}\n", []string{"impl A new", "impl A old"}, language.Rust},
		{"a property named import", "const { import: esm, require: cjs } = f()\n", "const { import: esm, require: cjs } = g()\n", []string{"esm both", "cjs both"}, language.TypeScript},
		{"properties named like statements", "const { export: esm, await: aw, let: l } = f()\n", "const { export: esm, await: aw, let: l } = g()\n", []string{"esm both", "aw both", "l both"}, language.TypeScript},
		{"variable named like a statement", "let declare = 1, b = 2\n", "let declare = 1, b = 3\n", []string{"b both"}, language.TypeScript},
		{"array elements swapped", "const [a, b] = f()\n", "const [b, a] = f()\n", []string{"b both", "a both"}, language.TypeScript},
		{"array element moved", "const [, a] = f()\n", "const [a] = f()\n", []string{"a both"}, language.TypeScript},
		{"nested properties swapped", "const { x: { a }, y: { b } } = f()\n", "const { x: { b }, y: { a } } = f()\n", []string{"b both", "a both"}, language.TypeScript},
		{"property added", "const { a } = f()\n", "const { a, b } = f()\n", []string{"b new"}, language.TypeScript},
		{"doc comment of one of two methods", "impl A {\n    fn f() {}\n}\nimpl A {\n    /// x\n    #[inline]\n    fn f() {}\n}\n", "impl A {\n    fn f() {}\n}\nimpl A {\n    /// y\n    #[inline]\n    fn f() {}\n}\n", []string{"impl A::f both"}, language.Rust},
		{"value of one of two constants", "#[cfg(unix)]\nconst X: u8 = 1;\n#[cfg(windows)]\nconst X: u8 = 2;\n", "#[cfg(unix)]\nconst X: u8 = 3;\n#[cfg(windows)]\nconst X: u8 = 2;\n", []string{"X both"}, language.Rust},
		{"carriage return in Rust", "// x\ry\nfn a() {}\nfn b() { 1 }\n", "// x\ry\nfn a() {}\nfn b() { 2 }\n", []string{"b both"}, language.Rust},
		{"carriage return in TypeScript", "// x\rfunction a() {}\nfunction b() {}\n", "// x\rfunction a() {}\nfunction b() { a() }\n", []string{"b both"}, language.TypeScript},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := names(compare(t, tc.id, tc.old, tc.head)); !slices.Equal(got, tc.want) {
				t.Errorf("changes %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPropertiesNamedAlmostLikeKeywords(t *testing.T) {
	t.Parallel()
	var source strings.Builder
	var want []string
	for _, keyword := range []string{"import", "export", "type", "const", "let", "var", "declare", "using", "await"} {
		for _, suffix := range []string{"", "X", "_", "$", "1", "é"} {
			first, second := fmt.Sprintf("a%d", len(want)), fmt.Sprintf("b%d", len(want))
			fmt.Fprintf(&source, "const { %s%s: %s, q: %s } = f()\n", keyword, suffix, first, second)
			want = append(want, first+" both", second+" both")
		}
	}
	old := source.String()
	got := names(compare(t, language.TypeScript, old, strings.ReplaceAll(old, "f()", "g()")))
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

func TestVariableLooksAtItsStatement(t *testing.T) {
	t.Parallel()
	const old = "const { data } = useQuery({\n  stale: 1,\n})\n"
	changes := compare(t, language.TypeScript, old, strings.Replace(old, "1", "2", 1))
	want := []outline.Span{{Start: 1, End: 1}, {Start: 1, End: 3}}
	if len(changes) != 1 || !slices.Equal(changes[0].New.Look, want) {
		t.Fatalf("changes %+v, want data with the lines %v", changes, want)
	}
}

func TestServerThatRefusesTheClient(t *testing.T) {
	server := fake(t, `body='{"id":1,"error":{"message":"unsupported client"}}'
printf 'Content-Length: %d\r\n\r\n%s' "${#body}" "$body"
cat >/dev/null
`)
	_, err := server.Symbols(t.Context(), []byte("fn a() {}"))
	if err == nil || !strings.Contains(err.Error(), "unsupported client") || strings.Contains(err.Error(), "PATH") {
		t.Fatalf("error %v, want only the server's own reason", err)
	}
}

func TestDirectoryNameWithAPercentSign(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a%zz")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", dir)
	if got := names(compare(t, language.TypeScript, "let a = 1\n", "let a = 2\n")); !slices.Equal(got, []string{"a both"}) {
		t.Errorf("changes %q, want the variable", got)
	}
}

func TestServerIsNotToldTheRepository(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "env")
	server := fake(t, "/usr/bin/env > '"+seen+"'\n")
	const repository = "/the/repository"
	for _, name := range []string{"PWD", "OLDPWD", "GIT_DIR", "GIT_WORK_TREE"} {
		t.Setenv(name, repository)
	}
	if _, err := server.Symbols(t.Context(), []byte("fn a() {}")); err == nil {
		t.Fatal("the fake answered")
	}
	env, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	for entry := range strings.Lines(string(env)) {
		if strings.Contains(entry, repository) {
			t.Errorf("the server is told of the repository by %s", entry)
		}
	}
}

func TestSilentProgramWithoutTheProtocol(t *testing.T) {
	server := fake(t, "echo 'error: Unknown option'; exit 1\n")
	_, err := server.Symbols(t.Context(), []byte("fn a() {}"))
	if err == nil || strings.Contains(err.Error(), "says") || !strings.Contains(err.Error(), "does not speak the language server protocol") {
		t.Fatalf("error %v, want it not to quote the program", err)
	}
}
