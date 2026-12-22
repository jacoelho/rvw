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
		{Del: []reviewapi.Line{{Old: 6, Text: "gone"}}},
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
	if !m.Click(2, 6) || m.Side() != diffview.Old {
		t.Errorf("a click on an old number chose side %v", m.Side())
	}
	if at, _ := m.Lines(); at != (diffview.Lines{Start: 6, End: 6, Side: diffview.Old}) {
		t.Errorf("a click on old line 6 is at %+v", at)
	}
	if m.Click(53, 6) {
		t.Error("a selection can start where the new side has no line")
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
