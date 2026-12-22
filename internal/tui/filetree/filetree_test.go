package filetree_test

import (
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

func view(m *filetree.Model, width int) string {
	files := make([]reviewapi.File, 3)
	for i := range files {
		files[i].Status = reviewapi.FileModified
	}
	m.Resize(5)
	return ansi.Strip(m.View(theme.New(cells.Meter{}, theme.Dark), filetree.Facts{
		Files: files, Viewed: map[int]bool{1: true},
		Counts: map[int]reviewapi.FileCount{0: {Added: 12, Deleted: 3}, 2: {Binary: true}},
	}, width, theme.CursorActive))
}

func TestViewShowsStateInText(t *testing.T) {
	t.Parallel()
	var m filetree.Model
	m.SetRows(tree())
	want := strings.Join([]string{
		" ▾ one               1/2",
		"▸    M a          +12 -3",
		"   ✓ M b                ",
		" ▾ two               0/1",
		"     M c             bin",
	}, "\n")
	if got := view(&m, 24); got != want {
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
	if got := view(&m, 24); strings.Contains(got, "M a") || !strings.Contains(got, "▸▸ one") || !strings.Contains(got, "M c") {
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
