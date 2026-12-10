package iface_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/source"
)

func lines(a, b int) source.LineRange { return source.LineRange{Start: a, End: b} }

func at(file int, a, b int) *iface.Range {
	return &iface.Range{Path: "f.go", Lines: lines(a, b), Marks: &iface.Marks{File: file, Changed: make([]bool, b-a+1)}}
}

// TestJoin covers REQ-NAV-019: an agent entry joins each derived change it overlaps on the same
// file and side; one that overlaps none is a row of its own, after the derived rows.
func TestJoin(t *testing.T) {
	derived := []iface.Derived{
		{Name: "F", New: at(0, 10, 12)},
		{Name: "G", Old: at(0, 20, 20)},
		{Name: "H", New: &iface.Range{Path: "untouched.go", Lines: lines(1, 3)}},
	}
	agent := []iface.Entry{
		{Name: "flag", New: at(1, 10, 12)},
		{Name: "F and G", Old: at(0, 20, 20), New: at(0, 12, 14)},
		{Name: "G old as new", New: at(0, 20, 20)},
		{Name: "before F", New: at(0, 1, 9)},
	}
	got := iface.Join(derived, agent)
	want := []iface.Row{{Derived: &derived[0], Agent: []int{1}}, {Derived: &derived[1], Agent: []int{1}}, {Derived: &derived[2]}, {Agent: []int{0}}, {Agent: []int{2}}, {Agent: []int{3}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Join =\n%+v\nwant\n%+v", got, want)
	}
}

// TestDisagrees covers REQ-NAV-019: an agent's claim disagrees when exactly one of it and rvw's
// impact is breaking; no claim never disagrees.
func TestDisagrees(t *testing.T) {
	for _, tc := range []struct {
		agent, derived iface.Impact
		want           bool
	}{
		{iface.ImpactNone, iface.ImpactBreaking, false},
		{iface.ImpactAdditive, iface.ImpactBreaking, true},
		{iface.ImpactCompatible, iface.ImpactBreaking, true},
		{iface.ImpactBreaking, iface.ImpactAdditive, true},
		{iface.ImpactCompatible, iface.ImpactAdditive, false},
		{iface.ImpactAdditive, iface.ImpactAdditive, false},
		{iface.ImpactBreaking, iface.ImpactBreaking, false},
	} {
		if got := iface.Disagrees(tc.agent, tc.derived); got != tc.want {
			t.Errorf("Disagrees(%q, %q) = %v; want %v", tc.agent, tc.derived, got, tc.want)
		}
	}
}

// placer has one changed file, f.go at index 7, on the new side; its marks record the lines asked.
type placer struct{}

func (placer) Marks(_ context.Context, side source.Side, path string, lines source.LineRange) (*iface.Marks, error) {
	if side != source.SideNew || path != "f.go" {
		return nil, nil //nolint:nilnil // f.go's new side is the only changed file
	}
	return &iface.Marks{File: 7, Changed: []bool{lines.Start == 10, lines.End == 40}}, nil
}

// TestPlace covers REQ-API-004 and REQ-API-005: changes sort by package and name; a range keeps
// the whole declaration, with the placer's marks for it; a range outside the changed files has no
// marks; long messages are cut.
func TestPlace(t *testing.T) {
	long := strings.Repeat("é", 1000)
	got, _, err := iface.Place(t.Context(), placer{}, []iface.Extracted{
		{Package: "b", Name: "A", New: &iface.Site{Path: "f.go", Lines: lines(10, 40)}, Messages: []string{long}},
		{Package: "a", Name: "Z", Old: &iface.Site{Path: "g.go", Lines: lines(1, 2)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Z" || got[1].Name != "A" {
		t.Fatalf("Place = %+v; want Z of a, then A of b", got)
	}
	if r := got[0].Old; r.Marks != nil || r.Lines != lines(1, 2) {
		t.Errorf("range outside the changed files = %+v; want lines 1-2 and no marks", r)
	}
	r := got[1].New
	if r.Lines != lines(10, 40) || r.Marks == nil || r.Marks.File != 7 || !reflect.DeepEqual(r.Marks.Changed, []bool{true, true}) {
		t.Errorf("range in f.go = %+v %+v; want lines 10-40 in file 7, marked for lines 10-40", r, r.Marks)
	}
	if m := got[1].Messages[0]; len(m) > 1000+len("…") || !strings.HasSuffix(m, "…") || !utf8.ValidString(m) {
		t.Errorf("long message cut to %d bytes; want at most 1000 on a rune boundary and an ellipsis", len(m))
	}
}

// TestPlaceCap covers REQ-API-005 and REQ-API-006: past MaxDerived changes, the packages whose
// changes fit are kept whole and each package after them is named as not derived.
func TestPlaceCap(t *testing.T) {
	var in []iface.Extracted
	add := func(pkg string, n int) {
		for k := range n {
			in = append(in, iface.Extracted{Package: pkg, Name: fmt.Sprintf("N%05d", k)})
		}
	}
	add("c", 1)
	add("b", 2)
	add("a", iface.MaxDerived-1)
	got, not, err := iface.Place(t.Context(), placer{}, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != iface.MaxDerived-1 || got[0].Package != "a" || got[len(got)-1].Package != "a" {
		t.Errorf("Place kept %d changes; want the %d of package a", len(got), iface.MaxDerived-1)
	}
	var names []string
	for _, n := range not {
		if !strings.Contains(n.Reason, fmt.Sprint(iface.MaxDerived)) {
			t.Errorf("package %s not derived for %q; want the limit named", n.Package, n.Reason)
		}
		names = append(names, n.Package)
	}
	if !slices.Equal(names, []string{"b", "c"}) {
		t.Errorf("not derived = %v; want [b c]", names)
	}
}
