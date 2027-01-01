package diffview_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func splitDiff(height int, blocks ...reviewapi.Block) *diffview.Model {
	return splitHunks(height, reviewapi.Hunk{Header: "@@", Blocks: blocks})
}

func splitHunks(height int, hunks ...reviewapi.Hunk) *diffview.Model {
	m := new(diffview.Model)
	m.Resize(cells.Meter{}, 110, height)
	m.ToggleSplit()
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: hunks})
	return m
}

func sameLines(old, next, n int) (b reviewapi.Block) {
	for i := range n {
		b.Context = append(b.Context, reviewapi.Line{Old: old + i, New: next + i, Text: fmt.Sprintf("same %03d", next+i)})
	}
	return b
}

func removedLines(from, n int) (b reviewapi.Block) {
	for i := range n {
		b.Changes = append(b.Changes, reviewapi.ChangeRow{Old: &reviewapi.Line{Old: from + i, Text: fmt.Sprintf("removed %03d", from+i)}})
	}
	return b
}

func addedLines(from, n int) (b reviewapi.Block) {
	for i := range n {
		b.Changes = append(b.Changes, reviewapi.ChangeRow{New: &reviewapi.Line{New: from + i, Text: fmt.Sprintf("added %03d", from+i)}})
	}
	return b
}

func longLine(words int) reviewapi.Block {
	return reviewapi.Block{Context: []reviewapi.Line{{Old: 1, New: 1, Text: strings.Repeat("word ", words)}}}
}

func TestClickOnAVisibleRowKeepsBothPanes(t *testing.T) {
	t.Parallel()
	m := splitDiff(20, sameLines(1, 1, 50), addedLines(51, 200))
	m.Scroll(150)
	if got := viewWide(m, 110, 20); !strings.Contains(got, "added 150") || !strings.Contains(got, "same 041") {
		t.Fatalf("after the wheel:\n%s", got)
	}
	m.Click(3, 10)
	if got := viewWide(m, 110, 20); !strings.Contains(got, "added 150") || !strings.Contains(got, "▸same 041") {
		t.Errorf("after a click on old line 41:\n%s", got)
	}
}

func TestKeyboardReachesEveryLineOfAOneSidedFile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lines reviewapi.Block
		empty diffview.Side
		last  string
	}{
		"new file":     {addedLines(1, 300), diffview.Old, "added 300"},
		"deleted file": {removedLines(1, 300), diffview.New, "removed 300"},
	} {
		m := splitDiff(20, c.lines)
		m.SetSide(c.empty)
		for range 30 {
			m.Page(1)
		}
		if got := viewWide(m, 110, 20); !strings.Contains(got, c.last) {
			t.Errorf("%s: no %q after 30 pages:\n%s", name, c.last, got)
		}
	}
}

func TestRowsArrivingInTheOtherPaneKeepItsPlace(t *testing.T) {
	t.Parallel()
	m := splitDiff(20, sameLines(1, 1, 5), removedLines(6, 120), sameLines(126, 6, 60))
	m.Scroll(56)
	for name, change := range map[string]func(){
		"comment": func() { m.SetComments([]reviewapi.Comment{lineComment("c", reviewapi.New, 30, "body")}) },
		"wrap":    m.ToggleWrap,
		"editor":  func() { m.SetInset(&diffview.Inset{At: diffview.Lines{Start: 7, End: 7}, Rows: 4}) },
	} {
		change()
		if first, _, _ := strings.Cut(viewWide(m, 110, 20), "\n"); !strings.Contains(first, "removed 056") {
			t.Errorf("%s: the first row is %q, want old line 56", name, first)
		}
	}
}

func TestSwitchingSidesPutsTheCursorOnTheStartOfALine(t *testing.T) {
	t.Parallel()
	m := splitDiff(20, longLine(25), removedLines(2, 1))
	m.ToggleWrap()
	m.SetSide(diffview.Old)
	m.End()
	m.SetSide(diffview.New)
	if at, ok := m.Line(); !ok || at != (diffview.Lines{Start: 1, End: 1}) || !m.Select() {
		t.Errorf("the cursor is at %+v, %t, want new line 1", at, ok)
	}
}

func TestWheelIntoAWrappedLineKeepsTheCursorInTheView(t *testing.T) {
	t.Parallel()
	m := splitDiff(10, longLine(50), sameLines(2, 2, 60))
	m.ToggleWrap()
	m.Home()
	m.Scroll(3)
	if got := viewWide(m, 110, 10); !strings.Contains(got, "▸") {
		t.Errorf("no cursor in\n%s", got)
	}
}

func TestNextHunkShowsItsChangesInBothPanes(t *testing.T) {
	t.Parallel()
	m := splitHunks(20,
		reviewapi.Hunk{Header: "@@ one", Blocks: []reviewapi.Block{removedLines(1, 100), sameLines(101, 1, 3)}},
		reviewapi.Hunk{Header: "@@ two", Blocks: []reviewapi.Block{sameLines(150, 50, 3), removedLines(153, 5), sameLines(158, 53, 30)}})
	m.MoveHunk(-1)
	m.MoveHunk(1)
	if got := viewWide(m, 110, 20); !strings.Contains(got, "removed 153") || !strings.Contains(got, "▸@@ two") {
		t.Errorf("the next hunk shows\n%s", got)
	}
}

func TestSwitchingSidesAndBackReturnsToALineOfOneSide(t *testing.T) {
	t.Parallel()
	m := splitDiff(20, sameLines(1, 1, 5), addedLines(6, 200), sameLines(6, 206, 40))
	want := diffview.Lines{Start: 150, End: 150}
	m.GoTo(want)
	m.SetSide(diffview.Old)
	m.SetSide(diffview.New)
	if got, _ := m.Line(); got != want {
		t.Errorf("the cursor is at %v, want %v", got, want)
	}
	m.SetSide(diffview.Old)
	m.Move(3)
	paired, _ := m.Line()
	m.SetSide(diffview.New)
	if got, _ := m.Line(); got.Start != paired.Start+200 {
		t.Errorf("after moving to old line %d the cursor is at %v, want its pair", paired.Start, got)
	}
}

func TestLeavingACardOfANewFileStaysOnItsCode(t *testing.T) {
	t.Parallel()
	m := splitDiff(20, addedLines(1, 5))
	m.SetComments([]reviewapi.Comment{{ID: "c", Target: reviewapi.Target{Kind: reviewapi.TargetFile}, Body: "body"}})
	m.GoToComment("c")
	m.SetSide(diffview.Old)
	if m.Side() != diffview.New {
		t.Errorf("the cursor is on the side without code:\n%s", viewWide(m, 110, 20))
	}
}

func TestChosenSideSurvivesADeletedFile(t *testing.T) {
	t.Parallel()
	m := splitDiff(20, sameLines(1, 1, 5))
	m.SetSide(diffview.New)
	show := func(b reviewapi.Block) {
		m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Header: "@@", Blocks: []reviewapi.Block{b}}}})
	}
	show(removedLines(1, 5))
	show(sameLines(1, 1, 5))
	if m.Side() != diffview.New {
		t.Errorf("side %v, want New", m.Side())
	}
}

func TestSwitchingSidesAfterAMoveFollowsThePair(t *testing.T) {
	t.Parallel()
	m := splitDiff(20, sameLines(1, 1, 5), addedLines(6, 200), sameLines(6, 206, 40))
	m.GoTo(diffview.Lines{Start: 150, End: 150})
	m.SetSide(diffview.Old)
	m.Move(3)
	m.Move(-3)
	m.SetSide(diffview.New)
	if got, _ := m.Line(); got.Start != 206 {
		t.Errorf("cursor at %v, want new 206", got)
	}
}

func TestBorderOfACardStaysTheFirstRow(t *testing.T) {
	t.Parallel()
	m := splitDiff(10, sameLines(1, 1, 40))
	first := []reviewapi.Comment{lineComment("a", reviewapi.New, 2, "body")}
	m.SetComments(first)
	m.Scroll(5)
	before, _, _ := strings.Cut(viewWide(m, 110, 10), "\n")
	m.SetComments(append(first, lineComment("b", reviewapi.New, 30, "other")))
	after, _, _ := strings.Cut(viewWide(m, 110, 10), "\n")
	if !strings.Contains(before, "╰") || before != after {
		t.Errorf("top %q became %q", before, after)
	}
}

func TestOriginOfAnAdditionIsUnderlinedPastACard(t *testing.T) {
	t.Parallel()
	m := splitDiff(20, sameLines(1, 1, 3), addedLines(4, 3), sameLines(4, 7, 3))
	m.SetComments([]reviewapi.Comment{lineComment("a", reviewapi.New, 3, "body")})
	old := func() string {
		for l := range strings.SplitSeq(m.View(theme.New(cells.Meter{}, theme.Dark), theme.CursorActive, ""), "\n") {
			if strings.Contains(l, "same 003") {
				l, _, _ = strings.Cut(l, "─")
				return l
			}
		}
		return ""
	}
	if got := old(); !strings.Contains(got, "4") || !strings.Contains(got, "58;2") {
		t.Errorf("no underline on %q", got)
	}
}
