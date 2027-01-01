package worddiff_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/worddiff"
)

func TestAlignment(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		old, added []string
		want       [][2]int
	}{
		{"same call with rewritten arguments", []string{"l.line(&b.Del[i], nil)", "l.line(nil, &b.Add[i])"}, []string{"l.line(change.Old, change.New)"}, [][2]int{{0, 0}}},
		{"same prefix stronger later match", []string{"l.line(&b.Del[i], nil)", "l.line(change.Old, nil)"}, []string{"l.line(change.Old, change.New)"}, [][2]int{{1, 0}}},
		{"inserted paragraph", []string{"one old", "two old", "three old"}, []string{"guard()", "", "one new", "two new", "three new"}, [][2]int{{0, 2}, {1, 3}, {2, 4}}},
		{"repeated fields across declarations",
			[]string{`Context []Line "json:ctx,omitzero"`, `Del []Line "json:del,omitzero"`, `Add []Line "json:add,omitzero"`},
			[]string{`Context  []Line "json:ctx,omitzero"`, `Changes []ChangeRow "json:changes,omitzero"`, "}", "", "type ChangeRow struct {", `Old *Line "json:old,omitzero"`, `New *Line "json:new,omitzero"`},
			[][2]int{{0, 0}, {1, 1}}},
		{"fields in one declaration", []string{"Del []Line json del omitzero", "Add []Line json add omitzero"}, []string{"Old *Line json old omitzero", "New *Line json new omitzero"}, [][2]int{{0, 0}, {1, 1}}},
		{"leading guard", []string{"validate(user)", "save(user)", "notify(user)"}, []string{"authorize(ctx, user)", "validate(ctx, user)", "save(ctx, user)", "notify(ctx, user)"}, [][2]int{{0, 1}, {1, 2}, {2, 3}}},
		{"insert and remove", []string{"start(old)", "cleanup()", "finish(old)"}, []string{"start(next)", "finish(next)", "publish()"}, [][2]int{{0, 0}, {2, 1}}},
		{"punctuation", []string{"}", "", ")", "remove(old)"}, []string{"  }", " ", " )", "create(next)"}, nil},
		{"reindent", []string{"\treturn result"}, []string{"    return result"}, [][2]int{{0, 0}}},
		{"duplicates", []string{"save(old)", "save(old)"}, []string{"save(new)", "save(new)", "save(new)"}, [][2]int{{0, 0}, {1, 1}}},
		{"crossing", []string{"save(old)", "print(result, old)"}, []string{"print(result, new)", "save(new)"}, [][2]int{{1, 0}}},
		{"length", []string{strings.Repeat("a", 1001), "foo old"}, []string{"foo new"}, [][2]int{{1, 0}}},
		{"competing long rewrite", []string{strings.Repeat("foo old ", 100), "foo old"}, []string{"foo new"}, [][2]int{{1, 0}}},
		{"competing equal length rewrite", []string{"foo old" + strings.Repeat("+", 160), "foo old" + strings.Repeat("-", 160)}, []string{"foo new" + strings.Repeat("-", 160)}, [][2]int{{1, 0}}},
		{"edit cap", []string{strings.Repeat("x+", 160), "foo old"}, []string{strings.Repeat("x-", 160), "foo new"}, [][2]int{{1, 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got [][2]int
			for _, p := range worddiff.Align(t.Context(), tc.old, tc.added) {
				got = append(got, [2]int{p.Old, p.New})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("pairs %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAlignmentLengthCap(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ old, added, pairs int }{{1000, 1000, 1}, {1001, 1000, 0}, {1000, 1001, 0}} {
		old := strings.Repeat("a ", 400) + strings.Repeat("b", c.old-800)
		added := strings.Repeat("a ", 400) + strings.Repeat("c", c.added-800)
		if got := worddiff.Align(t.Context(), []string{old}, []string{added}); len(got) != c.pairs {
			t.Errorf("%d and %d characters: %d pairs, want %d", c.old, c.added, len(got), c.pairs)
		}
	}
}

func TestAlignmentAfterManySimilarInsertions(t *testing.T) {
	t.Parallel()
	var old, added []string
	var want []worddiff.Pair
	for i := range 60 {
		added = append(added, fmt.Sprintf("{Name: \"n%d\", Value: 9},", i))
	}
	for i := range 10 {
		old = append(old, fmt.Sprintf("{Name: \"a%d\", Value: 1},", i))
		added = append(added, fmt.Sprintf("{Name: \"a%d\", Value: 2},", i))
		want = append(want, worddiff.Pair{Old: i, New: 60 + i})
	}
	got := worddiff.Align(t.Context(), old, added)
	if !slices.EqualFunc(got, want, func(a, b worddiff.Pair) bool { return a.Old == b.Old && a.New == b.New }) {
		t.Errorf("pairs %v, want each old line with the line of its name", got)
	}
}

func TestAlignmentLimits(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if pairs := worddiff.Align(ctx, []string{"foo old"}, []string{"foo new"}); len(pairs) != 0 {
		t.Fatalf("canceled alignment produced %d pairs", len(pairs))
	}
	old := make([]string, worddiff.MaxLines)
	old[0] = "foo old"
	if pairs := worddiff.Align(t.Context(), old, []string{"foo new"}); len(pairs) != 0 {
		t.Fatalf("over budget produced %d pairs", len(pairs))
	}
}
