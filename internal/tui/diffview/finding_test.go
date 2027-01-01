package diffview_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diffview"
)

func at(line int, side diffview.Side) diffview.Lines {
	return diffview.Lines{Start: line, End: line, Side: side}
}

// longDiff leaves out new lines 1 to 9, which are old lines 1 to 9, and new lines 13 and 14, which are old lines
// 11 and 12.
func longDiff() reviewapi.FileDiff {
	return reviewapi.FileDiff{
		Kind: reviewapi.KindText, Old: reviewapi.FileSide{Lines: 12}, New: reviewapi.FileSide{Lines: 14},
		Hunks: []reviewapi.Hunk{{
			ChangedRows: 3, Header: "@@", GapBefore: &reviewapi.Gap{From: 1, To: 9, OldFrom: 1},
			Blocks: []reviewapi.Block{
				{Changes: []reviewapi.ChangeRow{
					{Old: &reviewapi.Line{Old: 10, Text: "old"}, New: &reviewapi.Line{New: 10, Text: "a"}},
					{New: &reviewapi.Line{New: 11, Text: "b"}},
					{New: &reviewapi.Line{New: 12, Text: "c"}},
				}},
			},
		}},
		GapAfter: &reviewapi.Gap{From: 13, To: 14, OldFrom: 11},
	}
}

func contextLines(from, to int) []reviewapi.Line {
	var out []reviewapi.Line
	for n := from; n <= to; n++ {
		old := n
		if n > 12 {
			old = n - 2
		}
		out = append(out, reviewapi.Line{Old: old, New: n, Text: "kept"})
	}
	return out
}

func TestGoTo(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		to   diffview.Lines
		want diffview.Reach
		asks int // a new line that must be among the asked ones
	}{
		"shown, new side":  {to: at(11, diffview.New), want: diffview.Reached},
		"shown, old side":  {to: at(10, diffview.Old), want: diffview.Reached},
		"before the hunk":  {to: at(5, diffview.New), want: diffview.Unloaded, asks: 5},
		"after, old side":  {to: at(12, diffview.Old), want: diffview.Unloaded, asks: 14},
		"past the end":     {to: at(99, diffview.New), want: diffview.PastEnd},
		"past the old end": {to: at(99, diffview.Old), want: diffview.PastEnd},
	} {
		var m diffview.Model
		m.Show(reviewapi.File{}, longDiff())
		view(&m, 20)
		reach, from, to := m.GoTo(c.to)
		if reach != c.want {
			t.Errorf("%s: GoTo returns %d, want %d", name, reach, c.want)
		}
		if reach == diffview.Unloaded {
			if from > c.asks || to < c.asks {
				t.Errorf("%s: asks for %d-%d, want lines with %d", name, from, to, c.asks)
			}
			m.AddContext(contextLines(from, to))
			reach, _, _ = m.GoTo(c.to)
			if reach != diffview.Reached {
				t.Errorf("%s: with the lines GoTo returns %d", name, reach)
			}
		}
		if got, _ := m.Line(); reach == diffview.Reached && got.Start != c.to.Start && c.to.Side == diffview.New {
			t.Errorf("%s: the cursor is on %v", name, got)
		}
	}
}

func TestUnfoldShowsAllLinesOfAGap(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Show(reviewapi.File{}, longDiff())
	view(&m, 30)
	if m.CanUnfold() {
		t.Fatal("a line can be unfolded")
	}
	m.End()
	if !m.CanUnfold() {
		t.Fatal("the gap after the last hunk cannot be unfolded")
	}
	from, to := m.Unfold()
	if from != 13 || to != 14 {
		t.Fatalf("Unfold asks for %d-%d, want 13-14", from, to)
	}
	m.AddContext(contextLines(from, to))
	got := view(&m, 30)
	if strings.Count(got, "kept") != 2 || strings.Contains(got, "2 unchanged lines") || !strings.Contains(got, "9 unchanged lines") {
		t.Errorf("after the lines came the view is\n%s", got)
	}
}

func cursorRow(view string) string {
	for l := range strings.SplitSeq(view, "\n") {
		if rest, ok := strings.CutPrefix(l, "▸"); ok {
			return rest
		}
	}
	return ""
}

func TestWhitespaceHunkIsOneRowUntilUnfolded(t *testing.T) {
	t.Parallel()
	const folded = "changed only in whitespace"
	d := longDiff()
	d.WsOnly = []bool{true}
	var m diffview.Model
	m.Show(reviewapi.File{}, d)
	if got := view(&m, 30); !strings.Contains(got, "3 lines "+folded) || strings.Contains(got, "@@") {
		t.Fatalf("a whitespace hunk shows as\n%s", got)
	}
	m.Home()
	for range 3 {
		if strings.Contains(cursorRow(view(&m, 30)), folded) {
			break
		}
		m.Move(1)
	}
	if from, _ := m.Unfold(); from != 0 {
		t.Errorf("Unfold on %q asks for lines", cursorRow(view(&m, 30)))
	}
	if got := view(&m, 30); !strings.Contains(got, "@@") || strings.Contains(got, folded) {
		t.Errorf("after Unfold the view is\n%s", got)
	}
}

func TestLongLinesWrapOrScroll(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("0123456789", 6)
	var m diffview.Model
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{
		Header: "@@", Blocks: []reviewapi.Block{{Changes: []reviewapi.ChangeRow{{New: &reviewapi.Line{New: 1, Text: text + "end"}}}}},
	}}})
	if got := view(&m, 6); strings.Contains(got, "end") {
		t.Fatalf("the end of a long line fits:\n%s", got)
	}
	m.Sideways(1000)
	if got := view(&m, 6); !strings.Contains(got, "end") {
		t.Errorf("scrolled as far as it goes the line is\n%s", got)
	}
	m.Sideways(-1000)
	m.ToggleWrap()
	got := view(&m, 6)
	_, code, _ := strings.Cut(got, "+ ")
	if joined := strings.Join(strings.Fields(code), ""); joined != text+"end" {
		t.Errorf("wrapped, the line reads %q:\n%s", joined, got)
	}
}

func TestEarlierCommentStandsBelowItsLine(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Show(reviewapi.File{}, longDiff())
	m.SetComments([]reviewapi.Comment{lineComment("c", reviewapi.New, 11, "today")})
	m.SetEarlier([]diffview.Earlier{{ID: "e", Title: "You  yesterday", Text: "again", At: at(11, diffview.New)}})
	got := view(&m, 30)
	line, earlier, today := strings.Index(got, "+ b"), strings.Index(got, "again"), strings.Index(got, "today")
	if line < 0 || line > earlier || earlier > today {
		t.Errorf("the line, the earlier and the new comment are at %d, %d, %d:\n%s", line, earlier, today, got)
	}
	m.GoTo(at(11, diffview.New))
	m.Move(1)
	if id, ok := m.Earlier(); !ok || id != "e" {
		t.Errorf("below the line is %q, %v", id, ok)
	}
	if _, ok := m.Comment(); ok {
		t.Error("an earlier comment counts as one of this review")
	}
}
