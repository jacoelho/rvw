package diffview_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func view(m *diffview.Model, height int) string {
	m.Resize(height)
	lines := strings.Split(ansi.Strip(m.View(theme.New(cells.Meter{}), 48, theme.CursorActive)), "\n")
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
				{Del: []reviewapi.Line{{Old: 10, Text: "old", NoEOL: true}}, Add: []reviewapi.Line{{New: 11, Text: "new"}}},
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
