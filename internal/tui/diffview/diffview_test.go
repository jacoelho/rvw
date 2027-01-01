package diffview_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/theme"
	"github.com/jacoelho/rvw/internal/worddiff"
)

func view(m *diffview.Model, height int) string {
	return viewWide(m, 48, height)
}

func viewWide(m *diffview.Model, width, height int) string {
	m.Resize(cells.Meter{}, width, height)
	lines := strings.Split(ansi.Strip(m.View(theme.New(cells.Meter{}, theme.Dark), theme.CursorActive, "")), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func TestTextDiff(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Show(reviewapi.File{}, reviewapi.FileDiff{
		Kind: reviewapi.KindText, Old: reviewapi.FileSide{Lines: 9999}, New: reviewapi.FileSide{Lines: 12000},
		Hunks: []reviewapi.Hunk{{
			Header: "@@ -9,2 +10,2 @@", GapBefore: &reviewapi.Gap{From: 1, To: 9, OldFrom: 1},
			Blocks: []reviewapi.Block{
				{Context: []reviewapi.Line{{Old: 9, New: 10, Text: "\tsame"}}},
				{Changes: []reviewapi.ChangeRow{{
					Old: &reviewapi.Line{Old: 10, Text: "old", NoEOL: true},
					New: &reviewapi.Line{New: 11, Text: "new"},
				}}},
			},
		}},
		GapAfter: &reviewapi.Gap{From: 12, To: 12, OldFrom: 11},
	})
	want := strings.Join([]string{
		"              ⋯ 9 unchanged lines",
		"              @@ -9,2 +10,2 @@",
		"▸     9    10       same",
		"     10       - old",
		"              \\ No newline at end of file",
		"           11 + new",
		"              ⋯ 1 unchanged line",
	}, "\n")
	if got := view(&m, 7); got != want {
		t.Errorf("View =\n%s\nwant\n%s", got, want)
	}
}

func TestGapUnderSincePreviousViewSaysWhatItComparesWith(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Show(reviewapi.File{}, reviewapi.FileDiff{
		Kind: reviewapi.KindText, Scope: reviewapi.ScopeSince, Old: reviewapi.FileSide{Lines: 3}, New: reviewapi.FileSide{Lines: 3},
		Hunks: []reviewapi.Hunk{{
			Header: "@@ -3 +3 @@", GapBefore: &reviewapi.Gap{From: 1, To: 2, OldFrom: 1},
			Blocks: []reviewapi.Block{{Changes: []reviewapi.ChangeRow{{New: &reviewapi.Line{New: 3, Text: "new"}}}}},
		}},
	})
	if got := view(&m, 3); !strings.Contains(got, "2 unchanged lines since then") {
		t.Errorf("View =\n%s\nwant the gap to name the previous view", got)
	}
}

func TestFileWithoutLines(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Show(reviewapi.File{OldPath: "a.bin", NewPath: "a.bin", NewMode: "100755"}, reviewapi.FileDiff{
		Kind: reviewapi.KindBinary, New: reviewapi.FileSide{Present: true, Size: 7},
	})
	got := view(&m, 3)
	for _, want := range []string{"Binary file: no line diff.", "old: a.bin", "new: a.bin (mode 100755)"} {
		if !strings.Contains(got, want) {
			t.Errorf("View has no %q:\n%s", want, got)
		}
	}
}

func TestMoveHunkStopsAtTheLastHunk(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	hunk := func(header string) reviewapi.Hunk {
		return reviewapi.Hunk{Header: header, Blocks: []reviewapi.Block{{Context: make([]reviewapi.Line, 5)}}}
	}
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{hunk("@@ one"), hunk("@@ two")}})
	for _, step := range []struct {
		want string
		by   int
	}{{"@@ two", 1}, {"@@ two", 1}, {"@@ one", -1}, {"@@ one", -1}} {
		m.MoveHunk(step.by)
		if got := view(&m, 1); !strings.Contains(got, step.want) {
			t.Errorf("after moving by %d the cursor is on %q, want %q", step.by, got, step.want)
		}
	}
}

func TestSideBySide(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Resize(cells.Meter{}, 100, 8)
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{
		Header: "@@ -1,3 +1,2 @@",
		Blocks: []reviewapi.Block{
			{Context: []reviewapi.Line{{Old: 1, New: 1, Text: "same"}}},
			{Changes: []reviewapi.ChangeRow{
				{Old: &reviewapi.Line{Old: 2, Text: "old a"}, New: &reviewapi.Line{New: 2, Text: "new a", NoEOL: true}},
				{Old: &reviewapi.Line{Old: 3, Text: "old b"}},
			}},
		},
	}}})
	m.ToggleSplit()
	m.Move(2)
	lines := strings.Split(viewWide(&m, 100, 5), "\n")
	for y, want := range [][]string{{"@@ -1,3 +1,2 @@"}, {"same", "1", "1", "same"}, {"old a", "-    2", "2 + new a"}, {"old b", "-    3", "◤", "▸\\ No newline at end of file"}} {
		rest := lines[y]
		for _, part := range want {
			var found bool
			_, rest, found = strings.Cut(rest, part)
			if !found {
				t.Errorf("row %d = %q, want %q in order", y, lines[y], want)
				break
			}
		}
	}
	m.Move(1)
	m.SetSide(diffview.Old)
	if got := viewWide(&m, 99, 8); m.Split() || !strings.Contains(got, "▸    3      - old b") {
		t.Errorf("a narrow view, split = %v, moved the cursor:\n%s", m.Split(), got)
	}
	if got := viewWide(&m, 100, 8); !m.Split() || !strings.Contains(got, "▸old b") {
		t.Errorf("a wide view again, split = %v, moved the cursor:\n%s", m.Split(), got)
	}
}

func TestChangedWordsAndSyntaxKeepTheText(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	emoji := string(rune(0x1f600))
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Blocks: []reviewapi.Block{{
		Changes: []reviewapi.ChangeRow{{New: &reviewapi.Line{
			New: 1, Text: emoji + " := old", Words: []worddiff.Range{{8, 11}},
			Spans: reviewapi.Spans{{Text: emoji + " := "}, {Class: highlight.ClassKeyword, Text: "old"}},
		}}},
	}}}}})
	m.Resize(cells.Meter{}, 40, 2)
	plain := theme.New(cells.Meter{}, theme.NoColor)
	got := m.View(plain, theme.CursorResting, "")
	if want := plain.Word(theme.CursorResting, theme.Added).Render("old"); !strings.Contains(got, want) {
		t.Errorf("the changed word is not %q in %q", want, got)
	}
	if text := ansi.Strip(got); !strings.Contains(text, "+ "+emoji+" := old") {
		t.Errorf("the line is %q", text)
	}
}

func TestLineThatGoesOnPastTheEdgeSaysSo(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{
		Header: "@@", Blocks: []reviewapi.Block{{Changes: []reviewapi.ChangeRow{
			{New: &reviewapi.Line{New: 1, Text: "0123456789"}},
			{New: &reviewapi.Line{New: 2, Text: "01234567"}},
		}}},
	}}})
	const width = 22 // 8 cells of code
	if got := viewWide(&m, width, 3); !strings.Contains(got, "+ 0123456…") || !strings.Contains(got, "+ 01234567") {
		t.Errorf("the cut line has no mark, or the whole one has:\n%s", got)
	}
	m.Sideways(8)
	if got := viewWide(&m, width, 3); !strings.Contains(got, "+ 23456789") {
		t.Errorf("at its end the line is\n%s", got)
	}
	m.ToggleWrap()
	if got := viewWide(&m, width, 4); strings.Contains(got, "…") {
		t.Errorf("a wrapped line is marked as cut:\n%s", got)
	}
}

func TestSplitRepaint(t *testing.T) {
	t.Parallel()
	m := numbered(120)
	m.ToggleSplit()
	draw := func(p theme.Palette) string { return m.View(theme.New(cells.Meter{}, p), theme.CursorActive, "") }
	dark := draw(theme.Dark)
	if light := draw(theme.Light); dark == light || ansi.Strip(light) != ansi.Strip(dark) {
		t.Error("palette switch did not repaint the same lines")
	}
	if plain := draw(theme.NoColor); !strings.Contains(ansi.Strip(plain), "◤") || strings.Contains(plain, "48;2;") {
		t.Error("monochrome view lost the deletion marker or retained colour")
	}
	m.Move(5)
	if at, _ := m.Line(); at.Start != 6 {
		t.Fatalf("moved to %+v, want new 6", at)
	}
	if got := strings.Split(ansi.Strip(draw(theme.Dark)), "\n")[6]; !strings.Contains(got, "▸   6") {
		t.Errorf("cursor on wrong row %q", got)
	}
	m.SetSide(diffview.Old)
	if at, _ := m.Line(); at.Start != 7 {
		t.Fatalf("paired old line = %+v, want old 7", at)
	}
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Blocks: []reviewapi.Block{{Changes: []reviewapi.ChangeRow{{New: &reviewapi.Line{New: 1, Text: "replacement"}}}}}}}})
	if got := draw(theme.Dark); !strings.Contains(got, "replacement") || strings.Contains(got, "text 1") || !strings.Contains(got, "◥") {
		t.Errorf("wrong file or arrow:\n%s", got)
	}
}

func TestOverlappingSplitConnectors(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Resize(cells.Meter{}, 120, 12)
	var changes reviewapi.Block
	for n := 1; n <= 5; n++ {
		changes.Changes = append(changes.Changes, reviewapi.ChangeRow{Old: &reviewapi.Line{Old: n, Text: "deleted"}})
	}
	blocks := []reviewapi.Block{changes}
	for n := 1; n <= 4; n += 2 {
		blocks = append(blocks, reviewapi.Block{Changes: []reviewapi.ChangeRow{{Old: &reviewapi.Line{Old: n + 5, Text: "before"}, New: &reviewapi.Line{New: n, Text: "after"}}}}, reviewapi.Block{Context: []reviewapi.Line{{Old: n + 6, New: n + 1, Text: "same"}}})
	}
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Blocks: blocks}}})
	m.ToggleSplit()
	screen := ansi.Strip(m.View(theme.New(cells.Meter{}, theme.NoColor), theme.CursorActive, ""))
	lines := strings.Split(screen, "\n")
	for _, y := range []int{1, 3} {
		if !strings.Contains(lines[y], "┌") || !strings.Contains(lines[y], "◢") || !strings.Contains(lines[y+5], "◤") || !strings.Contains(lines[y+5], "┘") {
			t.Fatalf("missing connection between rows %d and %d:\n%s", y, y+5, screen)
		}
	}
	if strings.Count(lines[4], "│") != 2 {
		t.Errorf("overlapping paths must occupy separate columns:\n%s", screen)
	}
}

func TestDeletionOriginUnderPairedConnector(t *testing.T) {
	t.Parallel()
	var m diffview.Model
	m.Resize(cells.Meter{}, 120, 12)
	m.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Blocks: []reviewapi.Block{{Changes: []reviewapi.ChangeRow{
		{Old: &reviewapi.Line{Old: 1}}, {Old: &reviewapi.Line{Old: 2}}, {Old: &reviewapi.Line{Old: 3}},
		{Old: &reviewapi.Line{Old: 4, Text: "before"}, New: &reviewapi.Line{New: 1, Text: "after"}},
		{Old: &reviewapi.Line{Old: 5, Text: "deleted"}},
	}}}}}})
	m.ToggleSplit()
	lines := strings.Split(m.View(theme.New(cells.Meter{}, theme.NoColor), theme.CursorActive, ""), "\n")
	_, arm, ok := strings.Cut(lines[1], "┌")
	if !ok || !strings.Contains(arm, "◢") || !strings.Contains(strings.Split(arm, "◢")[0], "\x1b[4") {
		t.Errorf("missing underline under the shared arm: %q", lines[1])
	}
}
