package declarations_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/language/go/declarations"
)

func TestPhysicalParts(t *testing.T) {
	old := `//go:build special

package main
//line elsewhere.go:500

/* π
   docs */
func (p *Parser[
    T, U,
]) Read(v T) {
    println("α")
}
func (b Buffer) Read() {}
var A, B = pair()
const (
    N = 10
)
type Reader interface{Read()}
`
	head := strings.NewReplacer("docs", "new docs", "α", "β", "b Buffer", "b *Buffer", "pair()", "tuple()", "N = 10", "N=10", "Read()}", "Write()}").Replace(old)
	crlf := func(s string) []byte { return []byte(strings.ReplaceAll(s, "\n", "\r\n")) }
	out, err := declarations.Compare(t.Context(), crlf(old), crlf(head))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Changes) != 5 {
		t.Fatalf("changes = %+v", out)
	}
	fn := out.Changes[0]
	if fn.Name != "Parser.Read" || fn.Header || !fn.Doc || !fn.Body || fn.Old == nil || fn.New == nil || *fn.New != *fn.Old ||
		fn.New.Header != (declarations.Span{Start: 8, End: 10}) || fn.New.Doc != (declarations.Span{Start: 6, End: 7}) || fn.New.Body != (declarations.Span{Start: 10, End: 12}) {
		t.Fatalf("parser = %+v at %+v", fn, fn.New)
	}
	for i, name := range []string{"Buffer.Read", "A, B", "N", "Reader"} {
		c := out.Changes[i+1]
		if c.Name != name || c.Doc || c.Body || !c.Header || c.Old == nil || c.New == nil {
			t.Errorf("want header-only change for %q, got %+v", name, c)
		}
	}
}

func TestOnlyUniqueNamesPair(t *testing.T) {
	for _, tt := range []struct {
		name, old, head string
		locations       int
	}{
		{"repeated init", "package p\nfunc init(){}\nfunc init(){}", "package p\nfunc init(){ f() }", 3},
		{"package change", "package p\nfunc F(){}", "package q\nfunc F(){}", 2},
		{"split group", "package p\nvar A,B=pair()", "package p\nvar A = 1\nvar B = 2", 3},
		{"overlapping groups", "package p\nvar A,B=pair()\nvar B,C=pair()", "package p\nvar A,B=pair()", 1},
		{"duplicate group", "package p\nvar A,B=pair()\nvar A,B=pair()", "package p\nvar A,B=pair()", 1},
		{"reordering", "package p\nfunc A(){}\nfunc B(){}", "package p\nfunc B(){}\nfunc A(){}", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := declarations.Compare(t.Context(), []byte(tt.old), []byte(tt.head))
			if err != nil || len(out.Changes) != tt.locations {
				t.Fatalf("%+v, %v", out, err)
			}
			for _, c := range out.Changes {
				if (c.Old == nil) == (c.New == nil) {
					t.Errorf("expected one location for %+v", c)
				}
			}
		})
	}
}

func TestAmbiguousCopies(t *testing.T) {
	const assertions = "var _ io.Reader = (*T)(nil)\nvar _ io.Writer = (*T)(nil)\n"
	const repeated = "func init() { setup() }\n"
	const changed = "func init() { run() }\n"
	prefix := "package p\n" + strings.Repeat(assertions, 251)
	for _, tc := range []struct {
		name, old, head    string
		oldCount, newCount int
	}{
		{"unrelated edit", repeated + changed, "// unrelated\n\n" + repeated + changed, 0, 0},
		{"changed body", repeated + changed, repeated + "func init() { run(1) }\n", 1, 1},
		{"changed docs", repeated + changed, repeated + "// Run\n" + changed, 1, 1},
		{"one less copy", repeated + repeated, repeated, 1, 0},
		{"one more copy", repeated, repeated + repeated, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := declarations.Compare(t.Context(), []byte(prefix+tc.old), []byte(prefix+tc.head))
			if err != nil {
				t.Fatal(err)
			}
			if out.Omitted != 0 || len(out.Changes) != tc.oldCount+tc.newCount {
				t.Fatalf("got %d entries and %d omissions", len(out.Changes), out.Omitted)
			}
			old, head := 0, 0
			for _, c := range out.Changes {
				if c.Name != "init" || (c.Old == nil) == (c.New == nil) {
					t.Fatalf("expected one unpaired init location, got %+v", c)
				}
				if c.Old != nil {
					old++
				} else {
					head++
				}
			}
			if old != tc.oldCount || head != tc.newCount {
				t.Fatalf("got %d old and %d new locations", old, head)
			}
		})
	}
}

func TestSingleSidesAndNoPartialParses(t *testing.T) {
	valid := []byte("package p\nfunc F(){}")
	for _, before := range []bool{false, true} {
		var old, head []byte
		if before {
			old = valid
		} else {
			head = valid
		}
		out, err := declarations.Compare(t.Context(), old, head)
		if err != nil || len(out.Changes) != 1 || (out.Changes[0].Old != nil) != before || (out.Changes[0].New != nil) == before {
			t.Fatalf("%+v, %v", out, err)
		}
	}
	for _, bad := range []string{"", "package !", "package p\nfunc G(){}\n//line fictitious.go:10\nfunc broken("} {
		out, err := declarations.Compare(t.Context(), valid, []byte(bad))
		if err == nil || !strings.Contains(err.Error(), "new side") || strings.Contains(err.Error(), "fictitious") || len(out.Changes) != 0 {
			t.Fatalf("%+v, %v", out, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := declarations.Compare(ctx, valid, valid); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled comparison = %v", err)
	}
}

func TestBoundedOutline(t *testing.T) {
	var input strings.Builder
	input.WriteString("package p\n")
	for i := range 5001 {
		fmt.Fprintf(&input, "var X%d = 1\n", i)
	}
	out, err := declarations.Compare(t.Context(), nil, []byte(input.String()))
	if err != nil || len(out.Changes) != 500 || out.Changes[499].Name != "X499" || out.Omitted != 4501 {
		t.Fatalf("kept %d, omitted %d, %v", len(out.Changes), out.Omitted, err)
	}
}
