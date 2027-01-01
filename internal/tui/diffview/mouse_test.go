package diffview_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/diffview"
)

// numbered shows new lines 1 to 30 with a deleted line after line 5: row 0 is the hunk, row n is new line n up
// to 5, and row n+1 after it.
func numbered(width int) *diffview.Model {
	var before, after []reviewapi.Line
	for n := 1; n <= 30; n++ {
		line := reviewapi.Line{Old: n, New: n, Text: fmt.Sprintf("text %d", n)}
		if n <= 5 {
			before = append(before, line)
		} else {
			line.Old++
			after = append(after, line)
		}
	}
	m := new(diffview.Model)
	m.Resize(cells.Meter{}, width, 10)
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Blocks: []reviewapi.Block{
		{Context: before},
		{Changes: []reviewapi.ChangeRow{{Old: &reviewapi.Line{Old: 6, Text: "gone"}}}},
		{Context: after},
	}}}})
	return m
}

func TestDragSelectsLinesInBothDirections(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		drag []int
		want diffview.Lines
	}{
		"down":                        {[]int{4, 5}, diffview.Lines{Start: 3, End: 5}},
		"up":                          {[]int{1}, diffview.Lines{Start: 1, End: 3}},
		"up, then back":               {[]int{1, 2}, diffview.Lines{Start: 2, End: 3}},
		"past the start to the end":   {[]int{1, 8}, diffview.Lines{Start: 3, End: 7}},
		"onto a line without a new":   {[]int{6}, diffview.Lines{Start: 3, End: 5}},
		"up out of the view":          {[]int{-7}, diffview.Lines{Start: 1, End: 3}},
		"down out of the view, twice": {[]int{40, 40}, diffview.Lines{Start: 3, End: 10}},
		"back to where it began":      {[]int{4, 3}, diffview.Lines{Start: 3, End: 3}},
	} {
		m := numbered(80)
		if !m.Click(10, 3) {
			t.Fatalf("%s: no selection can start at the number of a line", name)
		}
		for _, y := range c.drag {
			m.Drag(y)
		}
		if got, _ := m.Lines(); got != c.want || !m.Selecting() {
			t.Errorf("%s: selected %+v, want %+v", name, got, c.want)
		}
	}
}

func TestClickChoosesTheRowAndTheSide(t *testing.T) {
	t.Parallel()
	m := numbered(100)
	m.ToggleSplit()
	if !m.Click(44, 6) || m.Side() != diffview.Old {
		t.Errorf("a click on an old number chose side %v", m.Side())
	}
	if at, _ := m.Lines(); at != (diffview.Lines{Start: 6, End: 6, Side: diffview.Old}) {
		t.Errorf("a click on old line 6 is at %+v", at)
	}
	if m.Click(49, 6) {
		t.Error("connector started a selection")
	}
	if !m.Click(58, 6) {
		t.Error("new number did not start a selection")
	}
	if at, ok := m.Line(); !ok || at != (diffview.Lines{Start: 6, End: 6}) {
		t.Errorf("new line beside deletion is %+v", at)
	}
	m.Drag(8)
	if at, _ := m.Lines(); at != (diffview.Lines{Start: 6, End: 8}) {
		t.Errorf("drag across compact rows gave %+v", at)
	}
	if m.Click(70, 4) {
		t.Error("a selection can start on the text of a line")
	}
	if at, _ := m.Lines(); at != (diffview.Lines{Start: 4, End: 4}) {
		t.Errorf("a click on the text of new line 4 is at %+v", at)
	}
}

func TestScrollKeepsTheCursorInTheView(t *testing.T) {
	t.Parallel()
	m := numbered(80)
	for _, step := range []struct {
		first string
		by    int
	}{{"text 3", 3}, {"text 21", 99}, {"@@", -99}} {
		m.Scroll(step.by)
		got := strings.Split(viewWide(m, 80, 10), "\n")
		if step.first != "@@" && !strings.HasSuffix(got[0], step.first) {
			t.Errorf("after scrolling by %d the first row is %q, want %q", step.by, got[0], step.first)
		}
		if all := strings.Join(got, "\n"); !strings.Contains(all, "▸") {
			t.Errorf("after scrolling by %d the cursor is not in\n%s", step.by, all)
		}
	}
}

func TestScrollLeavesASelection(t *testing.T) {
	t.Parallel()
	m := numbered(80)
	m.Click(3, 2)
	m.Drag(4)
	m.Scroll(12)
	if got := viewWide(m, 80, 10); strings.Contains(got, "text 4") {
		t.Errorf("the view did not scroll:\n%s", got)
	}
	if at, _ := m.Lines(); at != (diffview.Lines{Start: 2, End: 4}) {
		t.Errorf("scrolling changed the selection to %+v", at)
	}
}

func TestLongDeletionScrollsFromEitherSide(t *testing.T) {
	t.Parallel()
	var removed reviewapi.Block
	for i := range 120 {
		removed.Changes = append(removed.Changes, reviewapi.ChangeRow{Old: &reviewapi.Line{Old: i + 1, Text: fmt.Sprintf("removed %03d", i+1)}})
	}
	for _, s := range []diffview.Side{diffview.Old, diffview.New} {
		var m diffview.Model
		m.Resize(cells.Meter{}, 110, 8)
		m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Header: "@@", Blocks: []reviewapi.Block{
			removed, {Changes: []reviewapi.ChangeRow{{Old: &reviewapi.Line{Old: 121, Text: "former"}, New: &reviewapi.Line{New: 1, Text: "current"}}}},
		}}}})
		m.ToggleSplit()
		m.SetSide(s)
		m.Home()
		m.Scroll(50)
		screen := viewWide(&m, 110, 8)
		if !strings.Contains(screen, "removed 050") || !strings.Contains(screen, "current") {
			t.Fatalf("side %d midway:\n%s", s, screen)
		}
		m.Scroll(200)
		screen = viewWide(&m, 110, 8)
		if !strings.Contains(screen, "former") || !strings.Contains(screen, "current") {
			t.Fatalf("side %d at end:\n%s", s, screen)
		}
		m.Scroll(-200)
		screen = viewWide(&m, 110, 8)
		if !strings.Contains(screen, "removed 001") || !strings.Contains(screen, "◤") {
			t.Fatalf("side %d at start:\n%s", s, screen)
		}
	}
}

func TestWheelCrossesUnpairedRuns(t *testing.T) {
	t.Parallel()
	var changes reviewapi.Block
	for n := 1; n <= 120; n++ {
		changes.Changes = append(changes.Changes, reviewapi.ChangeRow{Old: &reviewapi.Line{Old: n, Text: fmt.Sprintf("before %03d", n)}})
	}
	for n := 1; n <= 120; n++ {
		changes.Changes = append(changes.Changes, reviewapi.ChangeRow{New: &reviewapi.Line{New: n, Text: fmt.Sprintf("after %03d", n)}})
	}
	var m diffview.Model
	m.Resize(cells.Meter{}, 110, 8)
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Blocks: []reviewapi.Block{changes}}}})
	m.ToggleSplit()
	m.Scroll(111)
	for _, step := range []struct {
		by          int
		left, right string
	}{
		{3, "before 113", "after 002"}, {3, "before 113", "after 005"}, {-3, "before 113", "after 002"}, {-3, "before 111", "after 001"},
	} {
		m.Scroll(step.by)
		top, _, _ := strings.Cut(viewWide(&m, 110, 8), "\n")
		if !strings.Contains(top, step.left) || !strings.Contains(top, step.right) {
			t.Fatalf("wheel by %d: first row %q, want %q and %q", step.by, top, step.left, step.right)
		}
	}
}

func TestOldSelectionSurvivesAutomaticSplit(t *testing.T) {
	t.Parallel()
	m := numbered(80)
	m.ToggleSplit()
	m.Move(5)
	if !m.Select() {
		t.Fatal("cannot select deletion")
	}
	m.Extend(1)
	m.Resize(cells.Meter{}, 110, 10)
	if got, _ := m.Lines(); got != (diffview.Lines{Side: diffview.Old, Start: 6, End: 7}) {
		t.Errorf("after resize: %+v", got)
	}
	m.Extend(-1)
	if got, _ := m.Lines(); m.Side() != diffview.Old || got != (diffview.Lines{Side: diffview.Old, Start: 6, End: 6}) {
		t.Errorf("after shrinking range: %+v on %d", got, m.Side())
	}
}
