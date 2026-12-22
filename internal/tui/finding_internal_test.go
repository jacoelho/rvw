package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diffview"
)

type testError string

func (e testError) Error() string { return string(e) }

func rowsFor(files ...int) []reviewapi.ArrangementRow {
	var out []reviewapi.ArrangementRow
	for _, f := range files {
		name := string(rune('a'+f)) + ".go"
		out = append(out, fileRow("f:"+name, name, f))
	}
	return out
}

func answerFilter(m *root, files ...int) {
	m.Update(arrangementLoaded{request: m.rowsRead.number, filter: m.filter, arrangement: reviewapi.Arrangement{Version: 1, Rows: rowsFor(files...)}})
}

func ctrl(key rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: key, Mod: tea.ModCtrl} }

func TestFilterKeepsOrClears(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go", "c.go")
	press(m, '/', 'c')
	if m.filter != "c" {
		t.Fatalf("typing filters by %q", m.filter)
	}
	answerFilter(m, 2)
	press(m, tea.KeyEnter)
	has(t, m, "a kept filter", "/c", "c.go")
	lacks(t, m, "a kept filter", "  M a.go")
	press(m, '/', 'z')
	answerFilter(m)
	has(t, m, "a filter without matches", "cz")
	press(m, tea.KeyEscape)
	answerFilter(m, 0, 1, 2)
	has(t, m, "a cleared filter", "  M a.go", "  M b.go")
	if m.wanted != 2 {
		t.Errorf("the filter left file %d, want 2", m.wanted)
	}
}

func TestLateRowsOfAnotherFilterAreDropped(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go", "c.go")
	press(m, '/', 'b')
	late := arrangementLoaded{request: m.rowsRead.number, filter: "b", arrangement: reviewapi.Arrangement{Rows: rowsFor(1)}}
	press(m, tea.KeyBackspace, 'c')
	m.Update(late)
	answerFilter(m, 2)
	lacks(t, m, "after the late rows", "M b.go")
	has(t, m, "after the late rows", "M c.go")
}

func TestOpeningAFileThatTheFilterHidesDropsTheFilter(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go", "c.go")
	press(m, '/', 'b')
	answerFilter(m)
	press(m, tea.KeyEnter)
	m.openAt(2, diffview.Lines{})
	if m.filter != "" || m.wanted != 2 {
		t.Errorf("filter %q, file %d; want no filter and file 2", m.filter, m.wanted)
	}
}

func gapDiff() reviewapi.FileDiff {
	d := diffOf("x")
	d.Old.Lines, d.New.Lines = 49, 50
	d.GapAfter = &reviewapi.Gap{From: 2, To: 50, OldFrom: 1}
	return d
}

func leftOut(from, to int) []reviewapi.Line {
	var out []reviewapi.Line
	for n := from; n <= to; n++ {
		out = append(out, reviewapi.Line{Old: n - 1, New: n, Text: "context"})
	}
	return out
}

func TestGoingToALineLoadsWhatIsLeftOut(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	loadShown(m, gapDiff())
	m.openAt(0, diffview.Lines{Start: 30, End: 30})
	if !m.contextRead.waiting {
		t.Fatal("the lines around line 30 are not asked for")
	}
	m.Update(contextLoaded{request: m.contextRead.number, lines: leftOut(2, 50), to: diffview.Lines{Start: 30, End: 30}})
	if at, _ := m.diff.Line(); at.Start != 30 {
		t.Errorf("the cursor is on line %d, want 30", at.Start)
	}
	m.openAt(0, diffview.Lines{Start: 99, End: 99})
	has(t, m, "a line past the end", "Line 99 is not shown: the file has no such line.")
}

func TestEnterOnAGapShowsItsLines(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, tea.KeyEnd)
	has(t, m, "on the gap", "enter show lines")
	press(m, tea.KeyEnter)
	m.Update(contextLoaded{request: m.contextRead.number, lines: leftOut(2, 50)})
	lacks(t, m, "after Enter", "unchanged line")
	has(t, m, "after Enter", "context")
}

func TestSearchOpensAFile(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go", "c.go")
	send(m, ctrl('k'))
	press(m, 'c')
	m.Update(filesFound{request: m.searchRead.number, files: []reviewapi.RankedFile{{File: 2}}})
	has(t, m, "the found file", "Search", "c.go")
	press(m, tea.KeyEnter)
	if m.wanted != 2 || m.dialog != dialogNone || m.focus != panelDiff {
		t.Errorf("Enter shows file %d with dialog %d in panel %d", m.wanted, m.dialog, m.focus)
	}
}

func TestFailedSearchSaysWhy(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	send(m, ctrl('k'))
	press(m, 'a')
	m.Update(filesFound{request: m.searchRead.number, err: testError("no route")})
	has(t, m, "a failed search", "Search failed: no route")
}

func TestSymbolGoesToItsLines(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	loadShown(m, diffOf("x"))
	press(m, tea.KeyTab, 'S')
	has(t, m, "a file without symbols", "only for Go files")
	d := gapDiff()
	d.Symbols = &reviewapi.Symbols{Entries: []reviewapi.Symbol{
		{Name: "Added", New: &reviewapi.SymbolSite{Header: [2]int{1, 1}}, Header: true},
		{Name: "Moved", New: &reviewapi.SymbolSite{Header: [2]int{40, 41}, First: 42}, Body: true},
	}}
	press(m, 'j')
	loadShown(m, d)
	press(m, 'S')
	has(t, m, "the symbols", "Changed symbols  2", "Added  header  new 1", "Moved  body  new 40")
	press(m, tea.KeyDown, tea.KeyEnter)
	m.Update(contextLoaded{request: m.contextRead.number, lines: leftOut(2, 50), to: diffview.Lines{Start: 42, End: 42}})
	if at, _ := m.diff.Line(); at.Start != 42 {
		t.Errorf("the cursor is on line %d, want the first changed line 42", at.Start)
	}
}

func TestSearchGoesOnInANewSnapshot(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	send(m, ctrl('k'))
	press(m, 'a', 'b')
	m.Update(review(2, "a.go", "ab.go"))
	if m.dialog != dialogSearch || m.search.Text() != "ab" || !m.searchRead.waiting {
		t.Errorf("the search has dialog %d, text %q, waiting %v; want it to go on", m.dialog, m.search.Text(), m.searchRead.waiting)
	}
}

func TestFrameFillsTheTerminalWithEachView(t *testing.T) {
	t.Parallel()
	for width := minWidth; width <= 140; width += 3 {
		m := started(t, width, 12, "a.go")
		msg := review(2, "a.go", "b.go")
		msg.session.Derives = true
		msg.session.Moved = []reviewapi.Moved{{From: reviewapi.Target{Kind: reviewapi.TargetFile, Path: "a.go"}, To: reviewapi.Target{Kind: reviewapi.TargetReview}}}
		m.Update(msg)
		d := gapDiff()
		d.Symbols = &reviewapi.Symbols{Entries: []reviewapi.Symbol{{Name: "Added", New: &reviewapi.SymbolSite{Header: [2]int{1, 1}}}}}
		loadShown(m, d)
		for _, keys := range []string{"", "m", "\x1b", "S", "\x1b", "3", "\t", "1", "/long filter", "\r"} {
			press(m, []rune(keys)...)
			lines := strings.Split(shownText(m), "\n")
			if len(lines) != 12 {
				t.Fatalf("width %d after %q: %d lines", width, keys, len(lines))
			}
			for i, l := range lines {
				if got := m.theme.Meter.Width(l); got != width {
					t.Fatalf("width %d after %q: line %d takes %d cells: %q", width, keys, i, got, l)
				}
			}
		}
	}
}

func TestSearchForALineOfTheShownFileAfterARefresh(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	send(m, ctrl('k'))
	m.Update(review(2, "a.go"))
	press(m, ':', '1', tea.KeyEnter)
	loadShown(m, diffOf("line"))
	if at, _ := m.diff.Line(); m.dialog != dialogNone || at.Start != 1 {
		t.Errorf("after :1 the cursor is on line %d, dialog %d", at.Start, m.dialog)
	}
}

func TestSymbolsCloseWhileTheirFileLoadsAgain(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	d := gapDiff()
	d.Symbols = &reviewapi.Symbols{Entries: []reviewapi.Symbol{{Name: "Gone", Old: &reviewapi.SymbolSite{Header: [2]int{1, 1}, First: 1}, Body: true}}}
	loadShown(m, d)
	press(m, tea.KeyTab, 'S')
	has(t, m, "the symbols", symbolsTitle)
	reload := draftWith(1)
	reload.draft.HideWhitespace = true
	m.Update(reload)
	m.Update(loadingShown{request: m.fileRead.number})
	lacks(t, m, "while the file loads", symbolsTitle)
	press(m, tea.KeyEnter)
}
