package filetree_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/filetree"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func group(key string, count int) reviewapi.ArrangementRow {
	return reviewapi.ArrangementRow{Kind: reviewapi.ArrangementDir, Key: key, Label: key, Count: count}
}

func leaf(name string, file int) reviewapi.ArrangementRow {
	return reviewapi.ArrangementRow{Kind: reviewapi.ArrangementFile, Key: name, Label: name, Depth: 1, File: &file}
}

func tree() []reviewapi.ArrangementRow {
	return []reviewapi.ArrangementRow{group("one", 2), leaf("a", 0), leaf("b", 1), group("two", 1), leaf("c", 2)}
}

func view(m *filetree.Model) string {
	files := make([]reviewapi.File, 3)
	for i := range files {
		files[i].Status = reviewapi.FileModified
	}
	m.Resize(5)
	return ansi.Strip(m.View(theme.New(cells.Meter{}, theme.Dark), filetree.Facts{
		Files: files, Viewed: map[int]bool{1: true}, Tags: map[int]string{1: "Δ"},
		Counts: map[int]reviewapi.FileCount{0: {Added: 12, Deleted: 3}, 2: {Binary: true}},
	}, 24, theme.CursorActive))
}

func TestViewShowsStateInText(t *testing.T) {
	t.Parallel()
	var m filetree.Model
	m.SetRows(tree())
	want := strings.Join([]string{
		" ▾ one               1/2",
		"▸    M a          +12 -3",
		"   ✓ M b               Δ",
		" ▾ two               0/1",
		"     M c             bin",
	}, "\n")
	if got := view(&m); got != want {
		t.Errorf("View =\n%s\nwant\n%s", got, want)
	}
}

func TestFoldHidesFilesAndSurvivesNewRows(t *testing.T) {
	t.Parallel()
	var m filetree.Model
	m.SetRows(tree())
	if m.Fold() {
		t.Error("a file row was folded")
	}
	m.Home()
	if !m.Fold() {
		t.Error("the group at the cursor was not folded")
	}
	m.SetRows(tree())
	if got := view(&m); strings.Contains(got, "M a") || !strings.Contains(got, "▸▸ one") || !strings.Contains(got, "M c") {
		t.Errorf("after folding the first group the list is\n%s", got)
	}
	m.MoveFile(1)
	if file, ok := m.File(); !ok || file != 2 {
		t.Errorf("the next file is %d, %v; want the first one that shows", file, ok)
	}
}

func TestScrolledListStaysUntilTheCursorMoves(t *testing.T) {
	t.Parallel()
	var m filetree.Model
	m.SetRows(tree())
	top := func() string {
		m.Resize(2)
		line, _, _ := strings.Cut(ansi.Strip(m.View(theme.New(cells.Meter{}, theme.Dark), filetree.Facts{Files: make([]reviewapi.File, 3)}, 12, theme.CursorActive)), "\n")
		return strings.TrimSpace(line)
	}
	top()
	m.Scroll(99)
	if got := top(); got != "▾ two" {
		t.Errorf("scrolled to the end the first row is %q", got)
	}
	if !m.Click(1) || m.Click(2) {
		t.Error("the view has two rows to click")
	}
	if file, _ := m.File(); file != 2 {
		t.Errorf("a click on the last row chose file %d", file)
	}
	m.Scroll(-99)
	m.Home()
	m.Move(1)
	if got := top(); got != "▾ one" {
		t.Errorf("after the cursor moved the first row is %q", got)
	}
}

func TestCursorStaysOnItsFile(t *testing.T) {
	t.Parallel()
	var m filetree.Model
	m.SetRows(tree())
	m.MoveFile(1)
	m.SetRows([]reviewapi.ArrangementRow{group("other", 3), leaf("c", 2), leaf("b", 1), leaf("a", 0)})
	if file, ok := m.File(); !ok || file != 1 {
		t.Errorf("after a new arrangement the cursor is on file %d, %v; want 1", file, ok)
	}
}

func TestMatchesIgnoreFoldedGroupsUntilTheWholeListIsBack(t *testing.T) {
	t.Parallel()
	var m filetree.Model
	m.SetRows(tree())
	m.Home()
	m.Fold()
	m.ShowMatches([]reviewapi.ArrangementRow{group("one", 1), leaf("a", 0)})
	if got := view(&m); !strings.Contains(got, "M a") {
		t.Errorf("the match in a folded group is not shown:\n%s", got)
	}
	m.Home()
	m.Fold()
	m.ShowMatches([]reviewapi.ArrangementRow{group("one", 1), leaf("a", 0)})
	if got := view(&m); strings.Contains(got, "M a") {
		t.Errorf("a group folded among matches opened again:\n%s", got)
	}
	m.SetRows(tree())
	if got := view(&m); strings.Contains(got, "M a") || !strings.Contains(got, "M c") {
		t.Errorf("after the filter the list is\n%s\nwant only the first group folded", got)
	}
}

func TestGroupHasTheFilesOfFoldedGroupsInIt(t *testing.T) {
	t.Parallel()
	inner := group("inner", 1)
	inner.Depth, inner.Collapsed = 1, true
	deep := leaf("deep", 2)
	deep.Depth = 2
	var m filetree.Model
	m.SetRows([]reviewapi.ArrangementRow{group("one", 3), leaf("b", 1), inner, deep, group("two", 1), leaf("a", 0)})
	if _, _, ok := m.Group(); ok {
		t.Error("a file is a group")
	}
	m.Home()
	if r, files, ok := m.Group(); !ok || r.Key != "one" || !slices.Equal(files, []int{1, 2}) {
		t.Errorf("Group = %q, %v, %v; want one with files 1 and 2", r.Key, files, ok)
	}
}

func TestMoveToNextPassesOnlyShownFiles(t *testing.T) {
	t.Parallel()
	var m filetree.Model
	m.SetRows(tree())
	unviewed := func(file int) bool { return file != 1 }
	if !m.MoveToNext(unviewed) {
		t.Fatal("there is a file after the first one")
	}
	if file, _ := m.File(); file != 2 {
		t.Errorf("the next file is %d, want 2", file)
	}
	if m.MoveToNext(unviewed) {
		t.Error("the list went on after its last file")
	}
	m.Home()
	m.Move(3)
	m.Fold()
	m.Home()
	if m.MoveToNext(func(file int) bool { return file == 2 }) {
		t.Error("a file of a folded group was chosen")
	}
}

func TestLongPathKeepsItsFileName(t *testing.T) {
	t.Parallel()
	var m filetree.Model
	m.SetRows([]reviewapi.ArrangementRow{group("one", 1), leaf("internal/store/store.go", 0)})
	if got := view(&m); !strings.Contains(got, "ore.go +12 -3") {
		t.Errorf("the list hides the name of the file:\n%s", got)
	}
}
