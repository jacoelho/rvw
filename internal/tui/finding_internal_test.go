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
	m.Update(filtered(m, files...))
}

// filtered returns the reply with the files that the filter leaves.
func filtered(m *root, files ...int) replied {
	filter := m.filter
	show := func(a reviewapi.Arrangement, err error) tea.Cmd { return m.showRows(filter, a, err) }
	return replyTo(&m.rowsRead, show, reviewapi.Arrangement{Version: 1, Rows: rowsFor(files...)}, nil)
}

func answerContext(m *root, to diffview.Lines, lines []reviewapi.Line) {
	show := func(c reviewapi.ContextLines, err error) tea.Cmd { return m.showContext(to, c.Lines, err) }
	m.Update(replyTo(&m.contextRead, show, reviewapi.ContextLines{Lines: lines}, nil))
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
	late := filtered(m, 1)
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
	answerContext(m, diffview.Lines{Start: 30, End: 30}, leftOut(2, 50))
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
	answerContext(m, diffview.Lines{}, leftOut(2, 50))
	lacks(t, m, "after Enter", "unchanged line")
	has(t, m, "after Enter", "context")
}

func TestSearchOpensAFile(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go", "c.go")
	send(m, ctrl('k'))
	press(m, 'c')
	m.Update(replyTo(&m.searchRead, m.showFiles, reviewapi.Files{Files: []reviewapi.RankedFile{{File: 2}}}, nil))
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
	m.Update(replyTo(&m.searchRead, m.showFiles, reviewapi.Files{}, error(testError("no route"))))
	has(t, m, "a failed search", "Search failed: no route")
}

func TestSymbolGoesToItsLines(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	loadShown(m, diffOf("x"))
	press(m, tea.KeyTab, 'S')
	has(t, m, "while the server reads", "Reading the declarations")
	m.Update(replyTo(&m.symbolsRead, m.showSymbols, reviewapi.Symbols{Unavailable: "tsc 7 or later is not on PATH"}, nil))
	has(t, m, "a file without symbols", "tsc 7 or later is not on PATH")
	press(m, tea.KeyEscape, 'j')
	loadShown(m, gapDiff())
	press(m, 'S')
	m.Update(replyTo(&m.symbolsRead, m.showSymbols, reviewapi.Symbols{Entries: []reviewapi.Symbol{
		{Name: "Added", New: &reviewapi.SymbolSite{Line: 1, First: 1}},
		{Name: "Moved", Old: &reviewapi.SymbolSite{Line: 39, First: 41}, New: &reviewapi.SymbolSite{Line: 40, First: 42}},
	}}, nil))
	has(t, m, "the symbols", "Changed symbols  2", "Added  only in  new 1", "Moved  changed  new 40")
	press(m, tea.KeyDown, tea.KeyEnter)
	answerContext(m, diffview.Lines{Start: 42, End: 42}, leftOut(2, 50))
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
		loadShown(m, gapDiff())
		for _, keys := range []string{"", "m", "\x1b", "S", "\x1b", "3", "\t", "1", "/long filter", "\r"} {
			press(m, []rune(keys)...)
			if keys == "S" {
				m.Update(replyTo(&m.symbolsRead, m.showSymbols, reviewapi.Symbols{Entries: []reviewapi.Symbol{
					{Name: strings.Repeat("impl Long for Name", 10), New: &reviewapi.SymbolSite{Line: 1, First: 1}},
				}}, nil))
			}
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
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, 'S')
	late := replyTo(&m.symbolsRead, m.showSymbols, reviewapi.Symbols{Entries: []reviewapi.Symbol{{Name: "Gone"}}}, nil)
	has(t, m, "the symbols", symbolsTitle)
	_, load := m.Update(draftOf(m, reviewapi.Draft{Draft: 1, HideWhitespace: true}))
	runSlow(m, load)
	lacks(t, m, "while the file loads", symbolsTitle)
	m.Update(late)
	if len(m.symbols.list.Entries) != 0 {
		t.Error("a reply for the closed window was kept")
	}
	press(m, tea.KeyEnter)
}

func TestSymbolsFollowTheScopeOfTheirFile(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, 'S')
	entries := reviewapi.Symbols{Entries: make([]reviewapi.Symbol, 3)}
	m.Update(replyTo(&m.symbolsRead, m.showSymbols, entries, nil))
	press(m, tea.KeyDown, tea.KeyDown)
	before := m.symbolsRead.number
	m.loadFile(m.shown)
	loadShown(m, gapDiff())
	has(t, m, "after the file loads in another scope", symbolsTitle)
	if !m.symbolsRead.waiting || m.symbolsRead.number == before {
		t.Error("the symbols of the new scope were not requested")
	}
	shownText(m)
	m.Update(replyTo(&m.symbolsRead, m.showSymbols, entries, nil))
	if m.symbols.row != 2 {
		t.Errorf("the cursor is on row %d, want the row 2 it was on", m.symbols.row)
	}
}

func TestSymbolsWithoutAFile(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	press(m, tea.KeyTab, 'S')
	if m.flash == "" {
		t.Error("the key gave no answer")
	}
}

func TestSymbolsPageUsesRowsBelowExplanation(t *testing.T) {
	t.Parallel()
	m := started(t, 60, 10, "a.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, 'S')
	var found reviewapi.Symbols
	for _, name := range []string{"one", "two", "three", "four", "five", "six", "seven"} {
		found.Entries = append(found.Entries, reviewapi.Symbol{Name: name, New: &reviewapi.SymbolSite{Line: 1, First: 1}})
	}
	m.Update(replyTo(&m.symbolsRead, m.showSymbols, found, nil))
	wantText(t, m, "1 to 4")
	press(m, tea.KeyPgDown)
	wantText(t, m, "▸ five")
	press(m, tea.KeyPgUp)
	wantText(t, m, "▸ one")
}

func TestOpeningAnOldLineKeepsTheSideOfTheNextFile(t *testing.T) {
	t.Parallel()
	m := started(t, 160, 24, "a.go", "b.go")
	loadShown(m, diffOf("x"))
	m.diff.ToggleSplit()
	m.diff.SetSide(diffview.New)
	m.openAt(0, diffview.Lines{Start: 1, End: 1, Side: diffview.Old})
	same := reviewapi.Line{Old: 1, New: 1, Text: "same"}
	m.diff.Show(reviewapi.File{}, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Blocks: []reviewapi.Block{{Context: []reviewapi.Line{same}}}}}})
	if m.diff.Side() != diffview.New {
		t.Error("the next file has the cursor on the old side")
	}
}
