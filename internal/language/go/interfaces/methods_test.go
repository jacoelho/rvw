package interfaces_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language/go/interfaces"
)

func methodChanges(t *testing.T, before, after string) []iface.Extracted {
	t.Helper()
	needGo(t)
	tree := func(src string) memTree {
		return memTree{"go.mod": "module example.com/m\n\ngo 1.27\n", "p.go": "package p\n" + src}
	}
	got, unchecked := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, tree(before), tree(after))
	if len(unchecked) != 0 {
		t.Fatal(unchecked)
	}
	return got
}

func TestIndependentMethodChanges(t *testing.T) {
	const base = "type Base struct{}\nfunc (Base) F() {}\ntype T struct{ Base }\n"
	got := methodChanges(t, base+"type U struct{}\n", base+"type U struct{ Base }\nfunc (T) F(x int) {}\n")
	var changed, gained bool
	for _, row := range got {
		switch row.Name {
		case "T":
			changed = row.Verdict == iface.VerdictBreaking && row.Old != nil && row.New != nil && row.New.Lines.Start == 4 &&
				strings.Contains(strings.Join(row.Messages, " "), "changed from func() to func(int)")
		case "U":
			gained = row.Verdict == iface.VerdictCompatible && strings.Contains(strings.Join(row.Messages, " "), "gained F")
		default:
			if row.Verdict == iface.VerdictBreaking || row.Name == "Base.F" {
				t.Errorf("unexpected attribution: %+v", row)
			}
		}
	}
	if !changed || !gained {
		t.Fatalf("expected only T breaking and U gaining F, got %+v", got)
	}
}

func TestDirectMethodSites(t *testing.T) {
	for _, tc := range []struct {
		name, old, head, method string
		line                    int
	}{
		{"generic interface", "type I[T any] interface {\nM(T)\n}", "type I[T any] interface {\nM(T,int)\n}", "I.M", 3},
		{"generic method", "type S struct{}\nfunc (S) M[T any](x T) {}", "type S struct{}\nfunc (S) M[T comparable](x T) {}", "S.M", 3},
		{"alias", "type a = int\ntype A struct{}\nfunc (A) Foo(a) {}", "type a = string\ntype A struct{}\nfunc (A) Foo(a) {}", "A.Foo", 4},
		{"pointer alias", "type T struct{}\ntype P = *T\nfunc (P) F(int) {}", "type T struct{}\ntype P = *T\nfunc (P) F(string) {}", "T.F", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := methodChanges(t, tc.old, tc.head)
			if len(got) != 1 || got[0].Name != tc.method || got[0].Verdict != iface.VerdictBreaking || got[0].Old == nil || got[0].New == nil || got[0].Old.Lines.Start != tc.line || got[0].New.Lines.Start != tc.line {
				t.Fatalf("want breaking %s at line %d on both sides, got %+v", tc.method, tc.line, got)
			}
		})
	}
}

func TestAliasedMethodHosts(t *testing.T) {
	const base = "type Base struct{}\nfunc (Base) F() {}\n"
	for _, tc := range []struct{ host, alias, want string }{
		{"T", "T", "T"},
		{"T", "*T", "T"},
		{"private", "private", "Alias"},
	} {
		before := base + "type " + tc.host + " struct{ Base }\ntype Alias = " + tc.alias + "\n"
		got := methodChanges(t, before, before+"func ("+tc.host+") F(int) {}\n")
		if len(got) != 1 || got[0].Name != tc.want || got[0].Verdict != iface.VerdictBreaking || got[0].New == nil || got[0].NewCause == nil {
			t.Errorf("alias of %s: want one breaking override on %s, got %+v", tc.alias, tc.want, got)
		}
	}
}

func TestAliasExposesPrivateMethods(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"type private struct{}\nfunc (private) F(int) {}", "type private struct{}\nfunc (private) F(string) {}"},
		{"type private interface{ F(int) }", "type private interface{ F(string) }"},
		{"type private interface{}", "type private interface{ F(string) }"},
	} {
		const alias = "\ntype Alias = private\n"
		got := methodChanges(t, tc.before+alias, tc.after+alias)
		if len(got) != 1 || got[0].Name != "Alias" || got[0].Verdict != iface.VerdictBreaking || got[0].Old == nil || got[0].New == nil || got[0].NewCause == nil {
			t.Errorf("expected change at Alias exposing %s, got %+v", tc.after, got)
		}
	}
}

func TestAmbiguousMethodOverrides(t *testing.T) {
	const before = "type Base struct{}\nfunc (Base) F() {}\ntype T struct{ Base }\ntype U struct{ Base }\n"
	got := methodChanges(t, before, before+"func (T) F(int) {}\nfunc (U) F(int) {}\n")
	if len(got) != 1 || got[0].Name != "" || got[0].Verdict != iface.VerdictBreaking || got[0].New != nil || got[0].Old != nil {
		t.Fatalf("expected a single unlocated diagnostic, got %+v", got)
	}
}

func TestMethodAdditionVerdicts(t *testing.T) {
	for _, tc := range []struct{ base, hosts, breaking string }{
		{"Base", "type U struct{Base}", "Base.F"},
		{"base", "type T interface{base}\ntype U struct{base}", "T"},
	} {
		before := "type " + tc.base + " interface{}\n" + tc.hosts
		got := methodChanges(t, before, strings.Replace(before, "interface{}", "interface{F()}", 1))
		want := map[string]iface.Verdict{tc.breaking: iface.VerdictBreaking, "U": iface.VerdictCompatible}
		for _, row := range got {
			if row.Verdict != want[row.Name] || row.New == nil {
				t.Errorf("wrong attribution: %+v", row)
			}
			delete(want, row.Name)
		}
		if len(want) > 0 {
			t.Errorf("missing %v in %+v", want, got)
		}
	}
}

func TestMethodOverrideTransitions(t *testing.T) {
	const base = "type Base struct{}\nfunc (Base) F() {}\ntype T struct{ Base }\n"
	for _, recv := range []string{"T", "*T"} {
		over := base + "func (" + recv + ") F(int) {}\n"
		for _, pair := range [][2]string{{base, over}, {over, base}} {
			got := methodChanges(t, pair[0], pair[1])
			if len(got) != 1 || got[0].Name != "T" || got[0].Verdict != iface.VerdictBreaking || (got[0].OldCause != nil) != (pair[0] == over) || (got[0].NewCause != nil) != (pair[1] == over) {
				t.Errorf("expected breaking T with the override as cause: %s -> %s: %+v", pair[0], pair[1], got)
			}
		}
	}
}

func TestMethodOrigins(t *testing.T) {
	const generic = "type base[P any] struct{}\nfunc (base[P]) F(P) {}\ntype T struct{base[int]}\n"
	const genericPointer = "type base[P any] struct{}\nfunc (*base[P]) F(P) {}\ntype T struct{base[int]}\n"
	const embedded = "type Base interface{F()}\ntype T interface{}"
	for _, tc := range []struct {
		name, old, head, want string
		cause                 bool
	}{
		{"generic argument", generic, strings.Replace(generic, "[int]", "[string]", 1), "T", false},
		{"generic argument and rename", generic, strings.NewReplacer("[int]", "[string]", "P", "Q").Replace(generic), "T", false},
		{"pointer generic argument", genericPointer, strings.Replace(genericPointer, "[int]", "[string]", 1), "T", false},
		{"generic declaration", generic, strings.Replace(generic, "F(P)", "F(P,int)", 1), "T", true},
		{"embedded interface", embedded, strings.Replace(embedded, "interface{}", "interface{Base}", 1), "T", false},
		{"type replaced by variable", embedded + "\ntype R struct{}", "type Base interface{F()}\ntype T interface{Base}\nvar R Base", "T", false},
		{"seal interface", "type I interface{ Foo() }", "type I interface{ Foo(); hidden() }", "I.hidden", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := methodChanges(t, tc.old, tc.head)
			for _, row := range got {
				if row.Verdict == iface.VerdictBreaking && row.Name == tc.want && row.New != nil && (row.NewCause != nil) == tc.cause {
					return
				}
			}
			t.Errorf("want breaking %s, cause = %v, got %+v", tc.want, tc.cause, got)
		})
	}
}
