package ifaceview_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/ifaceview"
	"github.com/jacoelho/rvw/internal/tui/theme"
	"github.com/jacoelho/rvw/internal/worddiff"
)

const width, height = 72, 24

var look = theme.New(cells.Meter{}, theme.Dark)

func lines(file, start, end int) *reviewapi.InterfaceRange {
	return &reviewapi.InterfaceRange{File: &file, Path: fmt.Sprintf("f%d.go", file), Start: start, End: end}
}

func derived(index int, name string, verdict reviewapi.Verdict) reviewapi.ReportRow {
	return reviewapi.ReportRow{
		Kind: reviewapi.RowDerived, Index: index, Name: name, Package: "example/p", Status: reviewapi.InterfaceModified, Verdict: verdict,
		Messages: []string{"changed from A to B"}, Old: lines(1, 5, 5), New: lines(2, 7, 8),
	}
}

func pageOf(list ...reviewapi.ReportRow) reviewapi.ReportPage {
	return reviewapi.ReportPage{State: reviewapi.DerivationComplete, Compared: 1, Rows: list, All: len(list), Total: len(list)}
}

func both(m *ifaceview.Model) string {
	m.Resize(cells.Meter{}, width, height)
	return ansi.Strip(m.List(look, 31, theme.CursorActive) + "\n" + m.Heading() + "\n" + m.View(look, theme.CursorResting))
}

func wants(t *testing.T, got string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(got, text) {
			t.Errorf("no %q in\n%s", text, got)
		}
	}
}

func TestRowAndItsCode(t *testing.T) {
	var m ifaceview.Model
	m.Reset(nil)
	row := derived(3, "Place", reviewapi.VerdictBreaking)
	page := pageOf(row, derived(4, "Other", reviewapi.VerdictCompatible))
	page.Unchecked, page.Symbols, page.BreakingSymbols = 2, 2, 1
	m.Show(m.Query(), page)
	wants(t, both(&m), "▸ ~ Place", "breaking", "Place  modified, breaking", "changed from A to B", "Loading…")

	of, ok := m.Quote()
	if want := (ifaceview.QuoteOf{Index: 3}); !ok || of != want {
		t.Fatalf("Quote = %v, %v, want %v", of, ok, want)
	}
	m.ShowQuote(of, reviewapi.InterfaceQuote{
		Rows: []reviewapi.QuoteRow{{Old: 5, Changed: true}, {New: 7}, {New: 8, Changed: true}},
		Old:  &reviewapi.Quote{Code: []string{"func Place(a int)"}},
		New:  &reviewapi.Quote{Code: []string{"// Place", "func Place()"}, Note: "1 line left out"},
	}, "")
	wants(t, both(&m),
		"· Before  f1.go:5 ", "After   f2.go:7-8", "   7   // Place", " 5   - func Place(a int)", "   8 + func Place()", "After: 1 line left out",
		"Only package example/p")
	wants(t, strings.Join(m.Coverage(), "\n"), "2 packages not checked", "Complete within scope · 1 package compared", "2 symbols, 1 breaking, 1 compatible by apidiff")
}

func TestCodeOfARowReadsAsADiff(t *testing.T) {
	row := derived(0, "T", reviewapi.VerdictBreaking)
	row.Old, row.New = lines(1, 10, 13), lines(1, 20, 24)
	var m ifaceview.Model
	m.Reset(nil)
	m.Show(m.Query(), pageOf(row))
	of, _ := m.Quote()
	m.ShowQuote(of, reviewapi.InterfaceQuote{
		Old:  &reviewapi.Quote{Code: []string{"type T struct {", "  a int", "  b int", "}"}},
		New:  &reviewapi.Quote{Code: []string{"type T struct {", "  a string", "  b int", "  c int", "}"}},
		Rows: []reviewapi.QuoteRow{{Old: 10, New: 20}, {Old: 11, Changed: true}, {New: 21, Changed: true}, {Old: 12, New: 22}, {New: 23, Changed: true}, {Old: 13, New: 24}},
	}, "")
	m.Resize(cells.Meter{}, width, height)
	var got []string
	for l := range strings.SplitSeq(ansi.Strip(m.View(look, theme.CursorNone)), "\n") {
		got = append(got, strings.TrimPrefix(strings.TrimRight(l, " "), "  "))
	}
	want := []string{"10 20   type T struct {", "11    -   a int", "   21 +   a string", "12 22     b int", "   23 +   c int", "13 24   }"}
	if !strings.Contains("\n"+strings.Join(got, "\n"), "\n"+strings.Join(want, "\n")+"\n\n") {
		t.Errorf("no\n%s\nin\n%s", strings.Join(want, "\n"), strings.Join(got, "\n"))
	}
}

func TestCauseOfAChangeElsewhereIsADiffToo(t *testing.T) {
	row := derived(0, "Store", reviewapi.VerdictCompatible)
	row.Old, row.New = lines(1, 5, 5), lines(1, 6, 6)
	row.OldCause, row.NewCause = lines(2, 30, 30), lines(2, 31, 31)
	quote := reviewapi.InterfaceQuote{
		Rows: []reviewapi.QuoteRow{{Old: 5, New: 6}}, CauseRows: []reviewapi.QuoteRow{{Old: 30, Changed: true}, {New: 31, Changed: true}},
		Old: &reviewapi.Quote{Code: []string{"type Store struct{ Limits }"}}, New: &reviewapi.Quote{Code: []string{"type Store struct{ Limits }"}},
		OldCause: &reviewapi.Quote{Code: []string{"type Limits struct{ A int }"}}, NewCause: &reviewapi.Quote{Code: []string{"type Limits struct{ A, B int }"}},
	}
	show := func(row reviewapi.ReportRow, quote reviewapi.InterfaceQuote) string {
		var m ifaceview.Model
		m.Reset(nil)
		m.Show(m.Query(), pageOf(row))
		of, ok := m.Quote()
		if !ok {
			t.Fatal("asks for no code")
		}
		m.ShowQuote(of, quote, "")
		return both(&m)
	}
	cause := []string{"Cause · Before  f2.go:30", "Cause · After   f2.go:31", " 30    - type Limits struct{ A int }", "    31 + type Limits struct{ A, B int }"}
	got := show(row, quote)
	wants(t, got, append(cause, "  5  6   type Store struct{ Limits }")...)
	if strings.Count(got, "No change on these lines.") != 1 {
		t.Errorf("does not say once that the declaration is the same:\n%s", got)
	}

	row.Old.File, row.New.File = nil, nil
	quote.Old, quote.New, quote.Rows = nil, nil, nil
	wants(t, show(row, quote), append(cause, "in an unchanged file")...)
}

func TestChangedWordsAndLongLines(t *testing.T) {
	row := derived(0, "F", reviewapi.VerdictBreaking)
	row.Old, row.New = lines(1, 1, 1), lines(1, 1, 1)
	long := "func F(" + strings.Repeat("a, ", 30) + "last "
	var m ifaceview.Model
	m.Reset(nil)
	m.Show(m.Query(), pageOf(row))
	of, _ := m.Quote()
	m.ShowQuote(of, reviewapi.InterfaceQuote{
		Rows: []reviewapi.QuoteRow{{Old: 1, Changed: true, Words: []worddiff.Range{{len(long), len(long) + 3}}}, {New: 1, Changed: true, Words: []worddiff.Range{{len(long), len(long) + 6}}}},
		Old:  &reviewapi.Quote{Code: []string{long + "int)"}}, New: &reviewapi.Quote{Code: []string{long + "string)"}},
	}, "")
	m.Resize(cells.Meter{}, width, height)
	view := m.View(look, theme.CursorNone)
	wants(t, view, look.Word(theme.CursorNone, theme.Deleted).Render("int"), look.Word(theme.CursorNone, theme.Added).Render("string"))
	wants(t, ansi.Strip(view), "last int)", "last string)")
}

func TestOpeningThePartsOfARow(t *testing.T) {
	var m ifaceview.Model
	m.Reset(nil)
	m.Show(m.Query(), pageOf(derived(0, "Place", reviewapi.VerdictBreaking)))
	both(&m)
	if got, ok := m.OpenRow(); !ok || got != (ifaceview.Target{File: 2, Line: 7}) {
		t.Errorf("OpenRow = %v, %v, want the lines after the change", got, ok)
	}
	if got, ok := m.Open(); !ok || got != (ifaceview.Target{File: 1, Line: 5, Old: true}) {
		t.Errorf("Open = %v, %v, want the lines before the change", got, ok)
	}
	m.Details().End()
	if _, ok := m.Open(); ok {
		t.Error("the last part opened a file")
	}
	if got := m.Query(); got.Package != "example/p" || got.Filter != reviewapi.FilterAll {
		t.Errorf("Query = %+v, want the row's package", got)
	}
	m.Show(m.Query(), pageOf(derived(0, "Place", reviewapi.VerdictBreaking)))
	wants(t, both(&m)+m.Title(), "All changes", "example/p")
}

func TestCursorTurnsPages(t *testing.T) {
	const total = 90
	page := func(offset, rows int) reviewapi.ReportPage {
		p := pageOf()
		for i := offset; i < min(total, offset+rows); i++ {
			p.Rows = append(p.Rows, derived(i, fmt.Sprintf("Row%d", i), reviewapi.VerdictCompatible))
		}
		p.Offset, p.Total, p.All = offset, total, total
		return p
	}
	var m ifaceview.Model
	m.Reset(nil)
	answer := func(rows int) {
		t.Helper()
		m.Show(m.Query(), page(m.Query().Offset, rows))
		m.Resize(cells.Meter{}, width, height)
	}
	at := func(want int) {
		t.Helper()
		if got, ok := m.Position(); !ok || got != want {
			t.Errorf("Position = %d, %v, want %d", got, ok, want)
		}
	}
	answer(ifaceview.PageRows)
	m.Move(39)
	at(40)
	m.Move(1)
	if got := m.Query().Offset; got != 40 {
		t.Fatalf("Offset = %d after the last row, want 40", got)
	}
	answer(ifaceview.PageRows)
	at(41)
	m.Move(-1)
	answer(ifaceview.PageRows)
	at(40)
	m.End()
	answer(ifaceview.PageRows)
	at(total)
	m.Home()
	answer(ifaceview.PageRows)
	at(1)

	m.End()
	m.Move(-1)
	answer(10)
	m.Move(-9)
	answer(10)
	answer(10)
	at(total - 10)
}

func TestLatePageChangesNothing(t *testing.T) {
	var m ifaceview.Model
	m.Reset(nil)
	first := m.Query()
	m.Show(first, pageOf(derived(0, "Place", reviewapi.VerdictBreaking)))
	m.NextFilter()
	m.Show(first, pageOf(derived(0, "Stale", reviewapi.VerdictBreaking)))
	if got := both(&m); strings.Contains(got, "Stale") {
		t.Errorf("a page for another filter is shown:\n%s", got)
	}
}

func TestBreakingChanges(t *testing.T) {
	seed := []reviewapi.InterfaceChange{
		{Name: "A", Status: reviewapi.InterfaceAdded, New: lines(0, 1, 1)},
		{Name: "B", Status: reviewapi.InterfaceRemoved, Impact: reviewapi.ImpactBreaking, Old: lines(0, 2, 2)},
	}
	agents := pageOf(reviewapi.ReportRow{Kind: reviewapi.RowAgent, Index: 0}, reviewapi.ReportRow{Kind: reviewapi.RowAgent, Index: 1})
	agents.State, agents.Compared = reviewapi.DerivationNone, 0

	t.Run("without a comparison they are the agent's", func(t *testing.T) {
		var m ifaceview.Model
		m.Reset(seed)
		m.Show(m.Query(), agents)
		if !m.NextBreaking(1) {
			t.Fatal("found no breaking change")
		}
		wants(t, both(&m), "▸ - B", "B  removed, breaking for the agent")
		if m.NextBreaking(1) {
			t.Error("found another breaking change")
		}
	})
	t.Run("with one the list has only them", func(t *testing.T) {
		var m ifaceview.Model
		m.Reset(seed)
		m.Show(m.Query(), pageOf(derived(0, "Place", reviewapi.VerdictBreaking)))
		m.NextBreaking(1)
		if got := m.Query(); got.Filter != reviewapi.FilterBreaking {
			t.Errorf("Query = %+v", got)
		}
	})
}

func TestEndOfTheAnalysisKeepsTheRowTheHumanReads(t *testing.T) {
	seed := []reviewapi.InterfaceChange{
		{Name: "A", Status: reviewapi.InterfaceModified, New: lines(0, 1, 1)},
		{Name: "B", Status: reviewapi.InterfaceModified, New: lines(0, 2, 2)},
	}
	running := pageOf(reviewapi.ReportRow{Kind: reviewapi.RowAgent, Index: 0}, reviewapi.ReportRow{Kind: reviewapi.RowAgent, Index: 1})
	running.State, running.Compared = reviewapi.DerivationRunning, 0
	done := pageOf(derived(0, "Place", reviewapi.VerdictBreaking))

	var m ifaceview.Model
	m.Reset(seed)
	m.Show(m.Query(), running)
	m.Show(m.Query(), done)
	if got := m.Query().Filter; got != reviewapi.FilterAll {
		t.Errorf("an unused view changed its filter to %s", got)
	}

	m.Reset(seed)
	m.Show(m.Query(), running)
	m.Move(1)
	m.Show(m.Query(), done)
	if got := m.Query().Filter; got != reviewapi.FilterAgent {
		t.Fatalf("filter %s, want the agent's changes", got)
	}
	agents := running
	agents.State, agents.Compared = reviewapi.DerivationComplete, 1
	m.Show(m.Query(), agents)
	wants(t, both(&m), "▸ ~ B", "rvw found no change on these lines")
}

func TestEmptyAndFailed(t *testing.T) {
	var m ifaceview.Model
	m.Reset(nil)
	wants(t, both(&m), "Loading…")
	m.Show(m.Query(), pageOf())
	wants(t, both(&m), "No matching changes")
	m.Fail("rvw is busy")
	wants(t, both(&m), "Could not read this page. rvw is busy")
	if _, ok := m.OpenRow(); ok {
		t.Error("opened a row that is not there")
	}
	if _, ok := m.Quote(); ok {
		t.Error("asks for code without a row")
	}
}

func TestViewsFillTheirSize(t *testing.T) {
	var m ifaceview.Model
	m.Reset(nil)
	long := derived(0, strings.Repeat("Long", 40), reviewapi.VerdictBreaking)
	long.Messages = []string{strings.Repeat("words ", 200)}
	m.Show(m.Query(), pageOf(long))
	for _, size := range [][2]int{{8, 1}, {40, 6}, {120, 30}} {
		m.Resize(cells.Meter{}, size[0], size[1])
		m.Details().End()
		for _, view := range []string{m.List(look, size[0], theme.CursorActive), m.View(look, theme.CursorActive)} {
			drawn := strings.Split(ansi.Strip(view), "\n")
			if len(drawn) != size[1] {
				t.Errorf("%d lines, want %d", len(drawn), size[1])
			}
			for _, l := range drawn {
				if w := ansi.StringWidth(l); w != size[0] {
					t.Errorf("line %q is %d cells, want %d", l, w, size[0])
				}
			}
		}
	}
}
