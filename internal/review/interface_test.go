package review_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

func interfaceSeed(entries ...string) string {
	return `{"interface": [` + strings.Join(entries, ",\n") + `]}`
}

type ifaceSummary struct {
	Name, Note string
	Impact     iface.Impact
	Status     iface.Status
	Old, New   string
}

func summarise(cs []iface.Entry) []ifaceSummary {
	span := func(r *iface.Range, side review.Side) string {
		if r == nil {
			return ""
		}
		marks := make([]string, len(r.Marks.Changed))
		for k, c := range r.Marks.Changed {
			marks[k] = map[bool]string{true: "c", false: "u"}[c]
		}
		return fmt.Sprintf("%d %s %s %d-%d %s", r.Marks.File, r.Path, side, r.Lines.Start, r.Lines.End, strings.Join(marks, ""))
	}
	out := make([]ifaceSummary, len(cs))
	for k, c := range cs {
		out[k] = ifaceSummary{Name: c.Name, Note: c.Note, Impact: c.Impact, Status: c.Status(), Old: span(c.Old, review.Old), New: span(c.New, review.New)}
	}
	return out
}

// TestStartSeedInterface covers REQ-CMT-018.
func TestStartSeedInterface(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	s, err := startSeed(t, fx, interfaceSeed(
		`{"name": "Short()", "impact": "additive", "note": "new helper", "new": {"path": "add.go", "start": 1, "end": 1}}`,
		`{"name": "Deleted", "old": {"path": "del.go", "start": 1, "end": 3}}`,
		`{"name": "A(x)", "impact": "breaking", "old": {"path": "a.go", "start": 1, "end": 3}, "new": {"path": "a.go", "start": 2, "end": 2}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	add, del, a := sourcetest.FileIndex(t, fx.last, pathAdded), sourcetest.FileIndex(t, fx.last, pathDeleted), sourcetest.FileIndex(t, fx.last, pathA)
	want := []ifaceSummary{
		{Name: "Short()", Note: "new helper", Impact: iface.ImpactAdditive, Status: iface.Added, New: fmt.Sprintf("%d add.go new 1-1 c", add)},
		{Name: "Deleted", Status: iface.Removed, Old: fmt.Sprintf("%d del.go old 1-3 ccc", del)},
		{
			Name: "A(x)", Impact: iface.ImpactBreaking, Status: iface.Modified,
			Old: fmt.Sprintf("%d a.go old 1-3 ucu", a), New: fmt.Sprintf("%d a.go new 2-2 c", a),
		},
	}
	if got := summarise(s.InterfaceChanges()); !reflect.DeepEqual(got, want) {
		t.Fatalf("InterfaceChanges = %+v\nwant %+v", got, want)
	}
	if n := len(s.Draft().Comments); n != 0 {
		t.Fatalf("interface changes added %d comments", n)
	}
}

func TestStartRejectsSeedInterface(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	ok := `{"name": "ok", "new": {"path": "add.go", "start": 1, "end": 1}}`
	newAdd := `"new": {"path": "add.go", "start": 1, "end": 1}`
	tests := map[string]struct{ entry, problem string }{
		"missing name":          {`{` + newAdd + `}`, "missing name"},
		"blank name":            {`{"name": "  ", ` + newAdd + `}`, "blank name"},
		"name over the limit":   {`{"name": "` + strings.Repeat("n", int(iface.MaxNameBytes)+1) + `", ` + newAdd + `}`, "name is 201 bytes"},
		"name with a newline":   {`{"name": "a\nb", ` + newAdd + `}`, "control character"},
		"duplicate name":        {`{"name": "ok", ` + newAdd + `}`, `name "ok" is interface change 1's`},
		"unknown impact":        {`{"name": "x", "impact": "minor", ` + newAdd + `}`, `impact "minor"`},
		"additive without new":  {`{"name": "x", "impact": "additive", "old": {"path": "del.go", "start": 1, "end": 1}}`, "additive change needs a new range"},
		"no range":              {`{"name": "x"}`, "neither an old nor a new range"},
		"unknown member":        {`{"name": "x", "kind": "func", ` + newAdd + `}`, "kind"},
		"range missing path":    {`{"name": "x", "new": {"start": 1, "end": 1}}`, "new range: missing path"},
		"end before start":      {`{"name": "x", "new": {"path": "add.go", "start": 2, "end": 1}}`, "end 1 is before start 2"},
		"range over 20 lines":   {`{"name": "x", "new": {"path": "long.go", "start": 1, "end": 21}}`, "21 lines; the limit is 20"},
		"line zero":             {`{"name": "x", "new": {"path": "add.go", "start": 0, "end": 0}}`, "line numbers start at 1"},
		"not a changed file":    {`{"name": "x", "new": {"path": "missing.go", "start": 1, "end": 1}}`, `"missing.go" is not a changed file`},
		"new holds context":     {`{"name": "x", "new": {"path": "a.go", "start": 1, "end": 2}}`, "new range a.go:1-2 holds a line the change does not add"},
		"old holds context":     {`{"name": "x", "old": {"path": "b.go", "start": 3, "end": 3}}`, "old range b.go:3 holds a line the change does not remove"},
		"two ranges unchanged":  {`{"name": "x", "old": {"path": "a.go", "start": 1, "end": 1}, "new": {"path": "a.go", "start": 1, "end": 1}}`, "neither range holds a removed or added line"},
		"new range on old side": {`{"name": "x", "new": {"path": "del.go", "start": 1, "end": 1}}`, `"del.go" is not a changed file on the new side`},
		"binary file":           {`{"name": "x", "new": {"path": "bin.dat", "start": 1, "end": 1}}`, "no line diff"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := openStore(t, t.TempDir(), review.DraftKey(fx.last))
			_, _, err := review.Start(t.Context(), st, fx.last, review.Fresh{Seed: parseSeed(t, interfaceSeed(ok, tt.entry))})
			assertStepProblems(t, err, "interface change 2: ")
			assertStepProblems(t, err, tt.problem)
			if fileExists(t, st.Path()) {
				t.Fatal("a rejected seed wrote a draft")
			}
		})
	}
}

func TestParseSeedInterfaceDocument(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"empty interface":        `{"interface": []}`,
		"interface not an array": `{"interface": {}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := review.ParseSeed(strings.NewReader(doc)); err == nil {
				t.Fatal("ParseSeed accepted the document")
			}
		})
	}
}

func TestStartSeedInterfaceCountLimit(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	entries := make([]string, iface.MaxEntries+1)
	for k := range entries {
		entries[k] = fmt.Sprintf(`{"name": "n%d", "new": {"path": "add.go", "start": 1, "end": 1}}`, k)
	}
	_, err := startSeed(t, fx, interfaceSeed(entries...))
	se, ok := errors.AsType[*review.SeedError](err)
	if !ok || !slices.ContainsFunc(se.Problems, func(p string) bool { return strings.Contains(p, "seed has 501 interface changes") }) {
		t.Fatalf("err = %v; want it to name the interface change limit", err)
	}
}

// TestValidateSeedInterface covers REQ-CMT-015: validation refuses what Start refuses.
func TestValidateSeedInterface(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	err := review.ValidateSeed(t.Context(), fx.last, parseSeed(t, interfaceSeed(`{"name": "x", "new": {"path": "a.go", "start": 1, "end": 1}}`)))
	assertStepProblems(t, err, "interface change 1: new range a.go:1 holds a line the change does not add")
	if err := review.ValidateSeed(t.Context(), fx.last, parseSeed(t, interfaceSeed(`{"name": "x", "new": {"path": "a.go", "start": 2, "end": 2}}`))); err != nil {
		t.Fatalf("ValidateSeed: %v", err)
	}
}

// TestStartPlacesSeedInterfaceOnARestoredDraft covers REQ-CMT-018 and REQ-DRF-003.
func TestStartPlacesSeedInterfaceOnARestoredDraft(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	dir := t.TempDir()
	s, _ := fx.start(t, dir, review.Seed{})
	if err := s.SetSummary("kept"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	st := openStore(t, dir, review.DraftKey(fx.last))
	s, o, err := review.Start(t.Context(), st, fx.last, review.Fresh{Seed: parseSeed(t, interfaceSeed(
		`{"name": "first", "new": {"path": "add.go", "start": 1, "end": 1}}`,
		`{"name": "stale", "new": {"path": "a.go", "start": 1, "end": 1}}`,
		`{"name": "gone", "old": {"path": "missing.go", "start": 1, "end": 1}}`,
		`{"name": "last", "old": {"path": "del.go", "start": 2, "end": 2}}`,
	))})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if got, want := o.DroppedInterfaceChanges(), []string{"stale", "gone"}; !slices.Equal(got, want) {
		t.Errorf("DroppedInterfaceChanges = %q; want %q", got, want)
	}
	var names []string
	for _, c := range s.InterfaceChanges() {
		names = append(names, c.Name)
	}
	if want := []string{"first", "last"}; !slices.Equal(names, want) {
		t.Fatalf("InterfaceChanges = %q; want %q", names, want)
	}
}

// TestRefreshPlacesInterfaceChanges covers REQ-SES-018.
func TestRefreshPlacesInterfaceChanges(t *testing.T) {
	t.Parallel()
	r := newRefreshRepo(t)
	dir := t.TempDir()
	snap := r.snapshot(t)
	st := openStore(t, dir, review.DraftKey(snap))
	s, _, err := review.Start(t.Context(), st, snap, review.Fresh{Seed: parseSeed(t, interfaceSeed(
		`{"name": "shifted", "new": {"path": "a.txt", "start": 15, "end": 15}}`,
		`{"name": "reverted", "new": {"path": "a.txt", "start": 5, "end": 5}}`,
		`{"name": "old side", "old": {"path": "old.txt", "start": 3, "end": 3}, "new": {"path": "old.txt", "start": 2, "end": 4}}`,
	))})
	if err != nil {
		t.Fatal(err)
	}
	a := slices.Concat([]string{"inserted"}, numbered("a", 20))
	a[15] = "a 15 changed"
	write(r.git, "a.txt", a)
	next := r.snapshot(t)
	res, err := s.Refresh(t.Context(), next, returns(openStore(t, dir, review.DraftKey(next))))
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if want := []string{"reverted"}; !slices.Equal(res.DroppedInterface, want) {
		t.Errorf("DroppedInterface = %q; want %q", res.DroppedInterface, want)
	}
	ai, oi := sourcetest.FileIndex(t, next, "a.txt"), sourcetest.FileIndex(t, next, "old.txt")
	want := []ifaceSummary{
		{Name: "shifted", Status: iface.Added, New: fmt.Sprintf("%d a.txt new 16-16 c", ai)},
		{Name: "old side", Status: iface.Modified, Old: fmt.Sprintf("%d old.txt old 3-3 c", oi), New: fmt.Sprintf("%d old.txt new 2-4 ucu", oi)},
	}
	if got := summarise(s.InterfaceChanges()); !reflect.DeepEqual(got, want) {
		t.Fatalf("InterfaceChanges = %+v\nwant %+v", got, want)
	}
}

// TestPlacerMarks covers REQ-API-004 and REQ-API-005: a derived range in a changed file is marked
// with the lines the change adds or removes, over at most the lines a quote shows; a range in a
// file the change does not touch on that side has no marks.
func TestPlacerMarks(t *testing.T) {
	t.Parallel()
	snap := newFixture(t).last
	p := review.NewPlacer(snap)
	fileOf := func(path string) int {
		for i := range snap.FileCount() {
			if snap.File(i).NewPath == path {
				return i
			}
		}
		t.Fatalf("%s is not a changed file", path)
		return -1
	}
	allAdded := make([]bool, review.MaxQuoteLines)
	for k := range allAdded {
		allAdded[k] = true
	}
	cases := []struct {
		name  string
		side  source.Side
		path  string
		lines source.LineRange
		want  *iface.Marks
	}{
		{"one changed line", source.SideNew, pathA, source.LineRange{Start: 1, End: 3}, &iface.Marks{File: fileOf(pathA), Changed: []bool{false, true, false}}},
		{"capped at a quote", source.SideNew, pathLong, source.LineRange{Start: 1, End: 30}, &iface.Marks{File: fileOf(pathLong), Changed: allAdded}},
		{"added file's old side", source.SideOld, pathLong, source.LineRange{Start: 1, End: 1}, nil},
		{"untouched file", source.SideNew, "untouched.go", source.LineRange{Start: 1, End: 1}, nil},
	}
	for _, tc := range cases {
		got, err := p.Marks(t.Context(), tc.side, tc.path, tc.lines)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: Marks(%s, %s, %v) = %+v, %v; want %+v", tc.name, tc.side, tc.path, tc.lines, got, err, tc.want)
		}
	}
}
