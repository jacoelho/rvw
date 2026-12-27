package outline_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/outline"
)

// parse reads one symbol from each line: its name, source and qualifier.
func parse(data []byte) ([]outline.Symbol, error) {
	var out []outline.Symbol
	for line := range strings.Lines(string(data)) {
		fields := append(strings.Fields(line), "", "", "")
		if fields[0] == "broken" {
			return nil, errors.New("broken source")
		}
		out = append(out, outline.Symbol{
			Name: fields[0], Source: []byte(fields[1]), Qualifier: fields[2],
			Line: len(out) + 1,
		})
	}
	return out, nil
}

func compare(ctx context.Context, old, head []byte) (outline.Diff, error) {
	return outline.Compare(ctx, outline.Side{Parse: parse, Data: old}, outline.Side{Parse: parse, Data: head})
}

func TestPairing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, old, head string
		want            []string // name, old line, new line
	}{
		{"edit", "a 1\nb 1", "a 1\nb 2", []string{"b 2 2"}},
		{"reordering", "a 1\nb 1", "b 1\na 1", nil},
		{"rename", "a 1", "b 1", []string{"a 1 -", "b - 1"}},
		{"edited twin with a qualifier", "open a unix\nopen a windows", "open b unix\nopen a windows", []string{"open 1 1"}},
		{"edited twin without a qualifier", "init a\ninit b", "init a\ninit c", []string{"init 2 -", "init - 2"}},
		{"moved twins", "init a\ninit b", "x 1\ninit a\ninit b", []string{"x - 1"}},
		{"one less copy", "init a\ninit a", "init a", []string{"init 2 -"}},
		{"one more copy", "init a", "init a\ninit a", []string{"init - 2"}},
		{"twins with new qualifiers", "f a x\nf b x", "f a y\nf b y", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			diff, err := compare(t.Context(), []byte(tc.old), []byte(tc.head))
			if err != nil {
				t.Fatal(err)
			}
			line := func(at *outline.Location) string {
				if at == nil {
					return "-"
				}
				return strconv.Itoa(at.Line)
			}
			var got []string
			for _, c := range diff.Changes {
				got = append(got, c.Name+" "+line(c.Old)+" "+line(c.New))
			}
			if !slices.Equal(got, tc.want) || diff.Omitted != 0 {
				t.Errorf("changes %q and %d omitted, want %q", got, diff.Omitted, tc.want)
			}
		})
	}
}

func TestAbsentSides(t *testing.T) {
	t.Parallel()
	diff, err := compare(t.Context(), []byte("a 1"), nil)
	if err != nil || len(diff.Changes) != 1 || diff.Changes[0].Old == nil || diff.Changes[0].New != nil {
		t.Errorf("a removed file gives %+v, %v; want a on the old side", diff, err)
	}
	diff, err = compare(t.Context(), nil, []byte("a 1"))
	if err != nil || len(diff.Changes) != 1 || diff.Changes[0].Old != nil || diff.Changes[0].New == nil {
		t.Errorf("an added file gives %+v, %v; want a on the new side", diff, err)
	}
}

func TestNoPartialComparison(t *testing.T) {
	t.Parallel()
	for side, data := range map[string][2]string{"old side": {"broken", "a 1"}, "new side": {"a 1", "broken"}} {
		diff, err := compare(t.Context(), []byte(data[0]), []byte(data[1]))
		if err == nil || !strings.Contains(err.Error(), side) || len(diff.Changes) != 0 {
			t.Errorf("%s broken: got %+v, %v; want only an error that names it", side, diff, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := compare(ctx, []byte("a 1"), []byte("a 2")); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled comparison: got %v", err)
	}
}

func TestBoundedOutline(t *testing.T) {
	t.Parallel()
	var input strings.Builder
	for i := range 5001 {
		input.WriteString("X" + strconv.Itoa(i) + " 1\n")
	}
	diff, err := compare(t.Context(), nil, []byte(input.String()))
	if err != nil || len(diff.Changes) != 500 || diff.Changes[499].Name != "X499" || diff.Omitted != 4501 {
		t.Fatalf("kept %d, omitted %d, %v", len(diff.Changes), diff.Omitted, err)
	}
}

func TestLongNamesAreOmitted(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("X", 100_000)
	diff, err := compare(t.Context(), nil, []byte("A"+long+" 1\nB"+long+" 1\nC 1\n"))
	if err != nil || len(diff.Changes) != 2 || diff.Changes[1].Name != "C" || diff.Omitted != 1 {
		t.Fatalf("kept %d, omitted %d, %v; want the first long name and C, and 1 omitted", len(diff.Changes), diff.Omitted, err)
	}
}
