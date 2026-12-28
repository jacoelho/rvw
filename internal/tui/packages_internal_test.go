package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diagramview"
)

// hubGraph has a hub with eight importers, of which the last by path has an added import, and a package with
// two changed files that the hub no longer imports.
func hubGraph() reviewapi.PackageGraph {
	g := reviewapi.PackageGraph{State: reviewapi.PackagesComplete, Packages: []reviewapi.GoPackage{
		{Path: "m/hub", Dir: "hub", Change: reviewapi.PackageChanged, Files: []int{1}},
		{Path: "m/two", Dir: "two", Change: reviewapi.PackageChanged, Files: []int{2, 0}},
	}}
	for i := range 8 {
		dir := fmt.Sprintf("user%d", i)
		g.Packages = append(g.Packages, reviewapi.GoPackage{Path: "m/" + dir, Dir: dir})
		g.Imports = append(g.Imports, reviewapi.PackageImport{From: i + 2, To: 0})
	}
	g.Imports[7].Change = reviewapi.PackageAdded
	g.Imports = append(g.Imports, reviewapi.PackageImport{From: 0, To: 1, Change: reviewapi.PackageRemoved})
	g.Start = []int{0, 9, 1}
	return g
}

func startedWithPackages(t *testing.T, width, height int) *root {
	t.Helper()
	m := newRoot(t.Context(), nil)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	msg := review(1, "a.go", "b.go", "c.go")
	msg.session.Packages = true
	m.Update(msg)
	return m
}

func showingPackages(t *testing.T, width, height int) *root {
	t.Helper()
	m := startedWithPackages(t, width, height)
	press(m, '4')
	m.Update(replyTo(&m.packagesRead, m.showPackages, hubGraph(), nil))
	return m
}

func wantText(t *testing.T, m *root, wants ...string) {
	t.Helper()
	got := shownText(m)
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("the screen lacks %q:\n%s", want, got)
		}
	}
}

func TestPackagesViewDrawsOnePackageWithItsNeighbours(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	wantText(t, m, "[4 Packages (2)]", "2 changed", "derived by rvw", "hub  imported by 8 (+1), imports 0 (-1)",
		"▸ ~ hub", "│ user7 ├", "│ user5 ├", "│ 1 more importer │", "│ ~ two │", " + added", " - removed", " ~ changed")
	if got := shownText(m); strings.Contains(got, "user6") {
		t.Errorf("an eighth importer is drawn:\n%s", got)
	}
}

func TestPackagesListShowsTheChangedImports(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	wantText(t, m, "▸ ~ hub", "  -   → two", "  +   → hub")
	press(m, tea.KeyDown)
	wantText(t, m, "▸ -   → two", "hub  imported by 8 (+1), imports 0 (-1)")
	press(m, tea.KeyEnter)
	if m.view != viewPackages || m.dialog != dialogNone {
		t.Errorf("Enter on an import shows view %d with dialog %d", m.view, m.dialog)
	}
}

func TestReviewOfGoChangesOpensOnItsFiles(t *testing.T) {
	t.Parallel()
	wantText(t, startedWithPackages(t, 120, 20), "[1 Files (3)]", "4 Packages")
}

func TestReviewWithoutGoPackagesOffersNoPackagesView(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 20, "a.md")
	press(m, '4')
	if got := shownText(m); strings.Contains(got, "Packages") || m.view != viewFiles {
		t.Errorf("the screen after 4 is\n%s", got)
	}
}

func TestChoosingAnImporterShowsIt(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	press(m, 'i')
	wantText(t, m, "8 importers of hub", "▸ + user7  import added", "    user6")
	press(m, tea.KeyEnd, tea.KeyEnter)
	wantText(t, m, "▸   user6", "user6  imported by 0, imports 1", "│ ~ hub │")
	press(m, 'i')
	wantText(t, m, "1 import of user6", "▸ ~ hub  package changed")
	press(m, tea.KeyTab)
	wantText(t, m, "0 importers of user6", "None.")
}

func TestEnterOnAPackageOpensItsFiles(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	press(m, tea.KeyEnd, tea.KeyEnter)
	wantText(t, m, "2 files in two", "▸ a.go", "  c.go")
	press(m, tea.KeyDown, tea.KeyEnter)
	if m.view != viewFiles || m.wanted != 2 {
		t.Errorf("Enter on c.go shows view %d, file %d", m.view, m.wanted)
	}
	press(m, '4', tea.KeyHome, tea.KeyEnter)
	if m.view != viewFiles || m.wanted != 1 {
		t.Errorf("Enter on hub shows view %d, file %d, want its file 1", m.view, m.wanted)
	}
}

func TestEnterOnAPackageWithoutFilesDoesNothing(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	press(m, tea.KeyDown, tea.KeyDown)
	before := shownText(m)
	press(m, tea.KeyEnter)
	if got := shownText(m); got != before || !strings.Contains(got, "▸   user7") {
		t.Errorf("Enter on user7 gives\n%s", got)
	}
}

func TestPackagesViewSaysWhyThereIsNoGraph(t *testing.T) {
	t.Parallel()
	for want, c := range map[string]struct {
		err   error
		graph reviewapi.PackageGraph
	}{
		"rvw is reading":            {graph: reviewapi.PackageGraph{State: reviewapi.PackagesRunning}},
		"many ":                     {graph: reviewapi.PackageGraph{State: reviewapi.PackagesFailed, Error: "too many packages"}},
		"The packages could not be": {err: errors.New("no route")},
	} {
		for _, width := range []int{minWidth, 120} {
			m := startedWithPackages(t, width, 20)
			press(m, '4')
			wantText(t, m, "rvw is reading")
			m.Update(replyTo(&m.packagesRead, m.showPackages, c.graph, c.err))
			press(m, tea.KeyTab, tea.KeyDown, tea.KeyRight, 'i', tea.KeyEnter)
			m.Update(tea.MouseWheelMsg{X: width - 1, Y: 6, Button: tea.MouseWheelDown})
			m.Update(tea.MouseClickMsg{X: width - 1, Y: 6, Button: tea.MouseLeft})
			wantText(t, m, want)
		}
	}
}

func TestPackagesAreReadAgainOnceTheyAreDerived(t *testing.T) {
	t.Parallel()
	m := startedWithPackages(t, 120, 20)
	press(m, '4')
	m.Update(replyTo(&m.packagesRead, m.showPackages, reviewapi.PackageGraph{State: reviewapi.PackagesRunning}, nil))
	status := reviewapi.Status{Generation: m.generation.ID(), CountsDone: true, GeneratedDone: true, Packages: reviewapi.PackagesRunning}
	m.Update(statusLoaded{status: status})
	if m.packagesRead.waiting {
		t.Error("the graph is requested while it is derived")
	}
	status.Packages = reviewapi.PackagesComplete
	m.Update(statusLoaded{status: status})
	if !m.packagesRead.waiting {
		t.Fatal("the graph is not requested after it was derived")
	}
	m.Update(replyTo(&m.packagesRead, m.showPackages, hubGraph(), nil))
	m.Update(statusLoaded{status: status})
	if m.packagesRead.waiting {
		t.Error("a complete graph is requested again")
	}
}

func TestRefreshReadsThePackagesOfTheNewSnapshot(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	press(m, 'i')
	late := replyTo(&m.packagesRead, m.showPackages, hubGraph(), nil)
	msg := review(2, "a.go")
	msg.session.Packages = true
	m.Update(msg)
	m.Update(late)
	if m.dialog != dialogNone || !m.packagesRead.waiting {
		t.Errorf("after the refresh dialog %d is open, and the graph is requested: %t", m.dialog, m.packagesRead.waiting)
	}
	wantText(t, m, "rvw is reading")
	m.Update(review(3, "a.md"))
	wantText(t, m, "[1 Files (1)]")
}

func TestPackagesFillTheTerminalAtEverySize(t *testing.T) {
	t.Parallel()
	for width := minWidth; width <= 140; width += 3 {
		m := showingPackages(t, width, 24)
		for _, keys := range []string{"", "i", "\t", "\x1b", "\t"} {
			press(m, []rune(keys)...)
			lines := strings.Split(shownText(m), "\n")
			if len(lines) != 24 {
				t.Fatalf("%d columns after %q: %d lines", width, keys, len(lines))
			}
			for _, line := range lines {
				if got := m.theme.Meter.Width(line); got != width {
					t.Fatalf("%d columns after %q: a line of %d cells: %q", width, keys, got, line)
				}
			}
		}
	}
}

func TestMouseSelectsAPackageThenOpensItsFile(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	clickOn(t, m, "~ two ")
	wantText(t, m, "▸ ~ two")
	clickOn(t, m, "~ hub ")
	clickOn(t, m, "~ hub ")
	if m.view != viewFiles || m.wanted != 1 {
		t.Errorf("two clicks on hub show view %d, file %d", m.view, m.wanted)
	}
}

func TestListOfNeighboursSaysWhichPartItShows(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 60, 10)
	press(m, 'i')
	wantText(t, m, "8 importers of hub, 1 to 6")
	press(m, tea.KeyEnd)
	wantText(t, m, "8 importers of hub, 3 to 8", "▸   user6")
}

func TestEveryLongListSaysWhichPartItShows(t *testing.T) {
	t.Parallel()
	const width, height = 60, 10
	names := make([]string, 9)
	for i := range names {
		names[i] = fmt.Sprintf("row%d", i+1)
	}
	withFile := func(t *testing.T, key rune) *root {
		t.Helper()
		m := started(t, width, height, "a.go")
		loadShown(m, gapDiff())
		press(m, tea.KeyTab, key)
		return m
	}
	for title, c := range map[string]struct {
		open        func(t *testing.T) *root
		first, last string
	}{
		"9 files in two": {first: "1 to 6", last: "4 to 9", open: func(t *testing.T) *root {
			t.Helper()
			m := newRoot(t.Context(), nil)
			m.Update(tea.WindowSizeMsg{Width: width, Height: height})
			msg, node := review(1, names...), reviewapi.Node{Label: "two"}
			for i := range names {
				node.Files = append(node.Files, i)
			}
			msg.session.Diagrams = []reviewapi.Diagram{{Title: "Flow", Nodes: []reviewapi.Node{node}}}
			m.Update(msg)
			press(m, tea.KeyEnter)
			return m
		}},
		"Changed symbols  9": {first: "1 to 4", last: "6 to 9", open: func(t *testing.T) *root {
			t.Helper()
			m := withFile(t, 'S')
			var found reviewapi.Symbols
			for _, name := range names {
				found.Entries = append(found.Entries, reviewapi.Symbol{Name: name, New: &reviewapi.SymbolSite{Line: 1, First: 1}})
			}
			m.Update(replyTo(&m.symbolsRead, m.showSymbols, found, nil))
			return m
		}},
		"Names on the line  9": {first: "1 to 6", last: "4 to 9", open: func(t *testing.T) *root {
			t.Helper()
			m := withFile(t, 'g')
			var found reviewapi.Definitions
			for _, name := range names {
				found.Names = append(found.Names, reviewapi.Definition{Name: name})
			}
			m.Update(replyTo(&m.definitionsRead, m.showDefinitions, found, nil))
			return m
		}},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			m := c.open(t)
			wantText(t, m, title+", "+c.first, "▸ row1")
			press(m, slices.Repeat([]rune{tea.KeyDown}, len(names)-1)...)
			wantText(t, m, title+", "+c.last, "▸ row9")
		})
	}
}

func placeIn(d *diagramview.Drawing) func(diagramview.Chart, error) tea.Cmd {
	return func(chart diagramview.Chart, err error) tea.Cmd {
		d.Place(chart, err)
		return nil
	}
}

func TestPackageBeforeStaysDrawnUntilTheNextIsLaidOut(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	wantText(t, m, "│ user5 ├")
	press(m, tea.KeyDown)
	late := replyTo(&m.drawingReads[viewPackages], placeIn(&m.packages.drawing), diagramview.Chart{}, nil)
	_, layOut := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := ansi.Strip(m.frame()); !strings.Contains(got, "│ user5 ├") {
		t.Errorf("the drawing of hub is gone before the one of user7 is laid out:\n%s", got)
	}
	runSlow(m, layOut)
	if got := ansi.Strip(m.frame()); !strings.Contains(got, "Drawing…") || strings.Contains(got, "│ user5 ├") {
		t.Errorf("a late layout is not announced:\n%s", got)
	}
	m.Update(late)
	if got := ansi.Strip(m.frame()); !strings.Contains(got, "Drawing…") {
		t.Errorf("a replaced layout is shown:\n%s", got)
	}
	wantText(t, m, "┃ user7 ┠")
}

func TestDrawingSaysWhyItFailed(t *testing.T) {
	t.Parallel()
	m := showingPackages(t, 140, 50)
	m.Update(replyTo(&m.drawingReads[viewPackages], placeIn(&m.packages.drawing), diagramview.Chart{}, errors.New("no room")))
	wantText(t, m, "The diagram could not be drawn: no room")
}

func TestNarrowDrawingShowsTheChangedImport(t *testing.T) {
	t.Parallel()
	g := reviewapi.PackageGraph{State: reviewapi.PackagesComplete, Start: []int{0, 1}, Packages: []reviewapi.GoPackage{
		{Path: "m/selected", Dir: "selected", Change: reviewapi.PackageChanged, Files: []int{0}},
		{Path: "m/wanted", Dir: "wanted"},
		{Path: "m/x", Dir: "a/very/long/path/of/an/importer"},
	}, Imports: []reviewapi.PackageImport{{From: 0, To: 1, Change: reviewapi.PackageAdded}, {From: 2, To: 0}}}
	m := startedWithPackages(t, 60, 20)
	press(m, '4')
	m.Update(replyTo(&m.packagesRead, m.showPackages, g, nil))
	press(m, tea.KeyTab)
	wantText(t, m, "~ selected", "│ wanted │")
}

func TestNeighbourRedrawWork(t *testing.T) {
	allocs := func(n int) float64 {
		g := hubGraph()
		long := strings.Repeat("長", 20)
		g.Packages[8].Dir = long
		for i := len(g.Packages); i < n; i++ {
			dir := fmt.Sprintf("user%03d", i)
			g.Packages = append(g.Packages, reviewapi.GoPackage{Path: "m/" + dir, Dir: dir, Change: reviewapi.PackageChanged})
			g.Imports = append(g.Imports, reviewapi.PackageImport{From: i, To: 0})
		}
		m := startedWithPackages(t, 60, 10)
		press(m, '4')
		m.Update(replyTo(&m.packagesRead, m.showPackages, g, nil))
		press(m, 'i')
		bottom := func() string {
			_, rest, _ := strings.Cut(shownText(m), "╰")
			border, _, _ := strings.Cut(rest, "╯")
			return border
		}
		first := bottom()
		press(m, tea.KeyEnd)
		wantText(t, m, "importers of hub", long)
		if first != bottom() {
			t.Error("the dialog changed width when the longest path scrolled into view")
		}
		return testing.AllocsPerRun(5, func() {
			press(m, tea.KeyEnd, tea.KeyHome)
			m.View()
		})
	}
	small, large := allocs(200), allocs(900)
	t.Logf("allocations redrawing six rows in graphs of 200 and 900 packages: %.0f and %.0f", small, large)
	if large > small+50 {
		t.Errorf("offscreen neighbours increase allocations from %.0f to %.0f", small, large)
	}
}
