package diffview_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diffview"
)

func lineComment(id string, side reviewapi.Side, line int, body string) reviewapi.Comment {
	return reviewapi.Comment{ID: id, Author: reviewapi.Human, Body: body, Target: reviewapi.Target{Kind: reviewapi.TargetLine, Side: side, Line: line}}
}

// commented shows old lines 9 and 10 and new lines 10 to 12 between two gaps.
func commented(comments ...reviewapi.Comment) *diffview.Model {
	var m diffview.Model
	m.Show(reviewapi.File{}, reviewapi.FileDiff{
		Kind: reviewapi.KindText,
		Hunks: []reviewapi.Hunk{{
			Header: "@@", GapBefore: &reviewapi.Gap{From: 2, To: 9, OldFrom: 1},
			Blocks: []reviewapi.Block{
				{Context: []reviewapi.Line{{Old: 9, New: 10, Text: "same"}}},
				{Changes: []reviewapi.ChangeRow{
					{New: &reviewapi.Line{New: 11, Text: "new"}},
					{Old: &reviewapi.Line{Old: 10, Text: "old"}, New: &reviewapi.Line{New: 12, Text: "more"}},
				}},
			},
		}},
		GapAfter: &reviewapi.Gap{From: 13, To: 14, OldFrom: 11},
	})
	m.SetComments(comments)
	return &m
}

func TestShiftedPairKeepsCommentAcrossViews(t *testing.T) {
	t.Parallel()
	m := commented(lineComment("a", reviewapi.Old, 10, "remark"))
	viewWide(m, 120, 20)
	if !m.MoveComment(1) {
		t.Fatal("no comment found")
	}
	m.ToggleSplit()
	split := strings.Split(viewWide(m, 120, 20), "\n")
	if !strings.Contains(split[3], "11 + new") || !strings.HasPrefix(split[3], " old ") || !strings.Contains(split[3], "-   10") ||
		!strings.Contains(split[4], "12 + more") || !strings.Contains(split[4], "You  old 10") {
		t.Errorf("split view lost the shifted pair or its comment:\n%s", strings.Join(split, "\n"))
	}
	if c, _ := m.Comment(); c.ID != "a" {
		t.Errorf("split cursor on comment %q", c.ID)
	}
	m.ToggleSplit()
	unified := strings.Split(viewWide(m, 120, 20), "\n")
	if !strings.Contains(unified[3], "- old") || !strings.Contains(unified[4], "You  old 10") ||
		!strings.Contains(unified[7], "+ new") || !strings.Contains(unified[8], "+ more") {
		t.Errorf("unified view lost source order or comment placement:\n%s", strings.Join(unified, "\n"))
	}
	if c, _ := m.Comment(); c.ID != "a" {
		t.Errorf("unified cursor on comment %q", c.ID)
	}
}

func TestCommentsAreBelowTheirLines(t *testing.T) {
	t.Parallel()
	seeded := lineComment("d", reviewapi.New, 14, "hidden")
	seeded.Author = reviewapi.Agent
	m := commented(
		reviewapi.Comment{ID: "a", Author: reviewapi.Human, Body: "whole", Target: reviewapi.Target{Kind: reviewapi.TargetFile}},
		lineComment("b", reviewapi.Old, 10, "a long remark about the line"),
		reviewapi.Comment{ID: "c", Author: reviewapi.Human, Body: "both", Target: reviewapi.Target{Kind: reviewapi.TargetRange, Side: reviewapi.New, Start: 10, End: 11}},
		seeded,
		lineComment("e", reviewapi.New, 99, "nowhere"),
	)
	want := strings.Join([]string{
		"            ╭ You  file",
		"            │ whole",
		"            ╰",
		"            ⋯ 8 unchanged lines",
		"            @@",
		"▸    9   10   same",
		"    10      - old",
		"            ╭ You  old 10",
		"            │ a long remark",
		"            │ about the line",
		"            ╰",
		"         11 + new",
		"            ╭ You  new 10-11",
		"            │ both",
		"            ╰",
		"         12 + more",
		"            ⋯ 2 unchanged lines",
		"            ╭ Agent  new 14",
		"            │ hidden",
		"            ╰",
		"            ╭ You  new 99",
		"            │ nowhere",
		"            ╰",
	}, "\n")
	if got := viewWide(m, 31, 23); got != want {
		t.Errorf("View =\n%s\nwant\n%s", got, want)
	}
}

func TestCursorStaysOnItsLineWhenCommentsArrive(t *testing.T) {
	t.Parallel()
	m := commented()
	viewWide(m, 60, 40)
	m.Move(2)
	m.SetComments([]reviewapi.Comment{lineComment("a", reviewapi.New, 10, "above")})
	if got, ok := m.Lines(); !ok || got != (diffview.Lines{Start: 11, End: 11}) {
		t.Errorf("the cursor went from new 11 to %v", got)
	}
}

func TestCursorOfADeletedCommentGoesToTheRowAbove(t *testing.T) {
	t.Parallel()
	m := commented(lineComment("a", reviewapi.New, 11, "gone"))
	viewWide(m, 60, 40)
	if !m.MoveComment(1) {
		t.Fatal("no comment found")
	}
	m.SetComments(nil)
	if got, ok := m.Lines(); !ok || got != (diffview.Lines{Start: 11, End: 11}) {
		t.Errorf("the cursor is at %v, want new 11", got)
	}
}

func TestSelectionHoldsTheLinesOfOneSide(t *testing.T) {
	t.Parallel()
	m := commented(lineComment("a", reviewapi.New, 10, "between"))
	viewWide(m, 60, 40)
	if !m.Select() {
		t.Fatal("no selection at a line")
	}
	m.Extend(1)
	m.Extend(1)
	m.Extend(1)
	if got, _ := m.Lines(); got != (diffview.Lines{Start: 10, End: 12}) {
		t.Errorf("the selection is %v, want new 10-12", got)
	}
	var signs strings.Builder
	for line := range strings.SplitSeq(viewWide(m, 60, 12), "\n") {
		signs.WriteRune([]rune(line + " ")[0])
	}
	if got, want := signs.String(), "  ┃    ┃▸   "; got != want {
		t.Errorf("the signs of the rows are %q, want %q", got, want)
	}
}

func TestSideBySideTheCursorPassesTheOtherSidesCards(t *testing.T) {
	t.Parallel()
	m := commented(lineComment("a", reviewapi.Old, 9, "left"), lineComment("b", reviewapi.New, 10, "right"))
	m.ToggleSplit()
	viewWide(m, 120, 40)
	m.Move(1)
	if c, _ := m.Comment(); c.ID != "b" {
		t.Errorf("below the line the new side has comment %q, want b", c.ID)
	}
	m.SetSide(diffview.Old)
	if c, ok := m.Comment(); ok && c.ID != "a" {
		t.Errorf("the old side is on comment %q", c.ID)
	}
}

func TestInsetTakesThePlaceOfItsComment(t *testing.T) {
	t.Parallel()
	m := commented(lineComment("a", reviewapi.New, 10, "first"), lineComment("b", reviewapi.New, 10, "second"))
	viewWide(m, 30, 14)
	m.SetInset(&diffview.Inset{Replaces: "a", At: diffview.Lines{Start: 10, End: 10}, Rows: 2})
	got := viewWide(m, 30, 14)
	if strings.Contains(got, "first") || !strings.Contains(got, "second") {
		t.Errorf("with an inset instead of the first comment the view is\n%s", got)
	}
	if x, y := m.InsetAt(); x != 12 || y != 3 {
		t.Errorf("InsetAt = %d, %d, want 12, 3", x, y)
	}
}

func TestSideBySideStartsOnTheSideOfTheCursor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		down int
		want diffview.Side
	}{
		"a line of both sides":     {0, diffview.New},
		"a comment on an old line": {1, diffview.Old},
		"a removed line":           {3, diffview.Old},
	} {
		m := commented(lineComment("a", reviewapi.Old, 9, "left"))
		viewWide(m, 120, 40)
		m.Move(c.down)
		m.ToggleSplit()
		if m.Side() != c.want {
			t.Errorf("from %s the focus goes to side %v, want %v", name, m.Side(), c.want)
		}
	}
}

func TestCursorNeverStandsBelowTheTextOfAComment(t *testing.T) {
	t.Parallel()
	m := commented(lineComment("a", reviewapi.New, 11, "one"))
	viewWide(m, 60, 40)
	m.MoveComment(1)
	for _, step := range []struct {
		by   int
		want string
	}{{1, "│ one"}, {1, "12 + more"}, {-1, "│ one"}} {
		m.Move(step.by)
		_, row, _ := strings.Cut(viewWide(m, 60, 40), "▸")
		if row, _, _ = strings.Cut(row, "\n"); !strings.Contains(row, step.want) && !strings.Contains(row, strings.Replace(step.want, "│", "┃", 1)) {
			t.Errorf("after moving by %d the cursor is on %q, want %q", step.by, row, step.want)
		}
	}
}
