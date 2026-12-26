package diagramview_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/diagramview"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func plain() theme.Theme { return theme.New(cells.Meter{}, theme.NoColor) }

// resize gives a drawing its size and waits for its layout.
func resize(m *diagramview.Drawing, width, height int) {
	resizeWith(m, diagramview.Surface{}, width, height)
}

func resizeWith(m *diagramview.Drawing, on diagramview.Surface, width, height int) {
	m.Resize(on, width, height)
	if plan, ok := m.Wanted(); ok {
		m.Place(diagramview.Arrange(context.Background(), plan))
		m.Resize(on, width, height)
	}
}

func drawn(d reviewapi.Diagram, width, height int) (*diagramview.Drawing, string) {
	var m diagramview.Drawing
	m.Show(d)
	resize(&m, width, height)
	return &m, ansi.Strip(m.View(plain()))
}

func pair(from, to reviewapi.Node, edge reviewapi.Edge) reviewapi.Diagram {
	edge.To = 1
	return reviewapi.Diagram{Title: "T", Nodes: []reviewapi.Node{from, to}, Edges: []reviewapi.Edge{edge}}
}

func TestLabelsAreDrawnAsWritten(t *testing.T) {
	t.Parallel()
	for _, label := range []string{
		"<b>M</b>", "`**bold**`", "$$x^2$$", "fa:fa-car go", "a<br>b", `a\nb`, "#35;x", "1. list", `say "hi"`, "日本語", "end", "a|b", "x --> y",
	} {
		_, got := drawn(pair(reviewapi.Node{Label: label}, reviewapi.Node{Label: "other"}, reviewapi.Edge{Label: label}), 120, 12)
		if n := strings.Count(got, label); n != 2 {
			t.Errorf("label %q is drawn %d times, want on its node and its edge:\n%s", label, n, got)
		}
	}
}

func TestHiddenCharactersInLabelsAreMarked(t *testing.T) {
	t.Parallel()
	_, got := drawn(pair(reviewapi.Node{Label: "a\u202eb"}, reviewapi.Node{Label: "c"}, reviewapi.Edge{}), 120, 12)
	if !strings.Contains(got, "a<U+202E>b") {
		t.Errorf("the label hides U+202E:\n%s", got)
	}
}

func TestChangedPartsCarryTheirSign(t *testing.T) {
	t.Parallel()
	_, got := drawn(pair(reviewapi.Node{Label: "new", Change: "added"}, reviewapi.Node{Label: "same"}, reviewapi.Edge{Label: "gone", Change: "removed"}), 120, 12)
	for _, want := range []string{"│ + new", "- gone", "│ same", "+ added", "- removed"} {
		if !strings.Contains(got, want) {
			t.Errorf("the drawing lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "~") {
		t.Errorf("the drawing shows a mark that the diagram does not use:\n%s", got)
	}
}

func chain(n int) reviewapi.Diagram {
	d := reviewapi.Diagram{Title: "Chain"}
	for i := range n {
		d.Nodes = append(d.Nodes, reviewapi.Node{Label: strings.Repeat(string(rune('a'+i)), 5)})
		if i > 0 {
			d.Edges = append(d.Edges, reviewapi.Edge{From: i - 1, To: i})
		}
	}
	return d
}

func TestScrollingStopsAtTheEndsOfTheDrawing(t *testing.T) {
	t.Parallel()
	m, first := drawn(chain(12), 40, 8)
	if !strings.Contains(first, "aaaaa") || strings.Contains(first, "lllll") || !strings.Contains(first, "more →") {
		t.Fatalf("the start of a wide drawing is\n%s", first)
	}
	m.Sideways(10_000)
	last := ansi.Strip(m.View(plain()))
	if !strings.Contains(last, "│ lllll │") || !strings.Contains(last, "more ← ") || strings.Contains(last, "← →") {
		t.Errorf("the end of a wide drawing is\n%s", last)
	}
	m.Home()
	m.Sideways(-5)
	m.Move(-3)
	if got := ansi.Strip(m.View(plain())); got != first {
		t.Errorf("back at the start the drawing is\n%s\nwant\n%s", got, first)
	}
}

func TestViewFillsItsSize(t *testing.T) {
	t.Parallel()
	d := chain(3)
	d.Note = strings.Repeat("a long note ", 20)
	d.Nodes[0].Note = strings.Repeat("why ", 60)
	for _, size := range [][2]int{{99, 30}, {39, 6}, {20, 3}, {10, 1}} {
		var m diagramview.Drawing
		m.Show(d)
		m.Describe(0)
		resize(&m, size[0], size[1])
		lines := strings.Split(ansi.Strip(m.View(plain())), "\n")
		if len(lines) != size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w != size[0] {
				t.Errorf("%v: a line of %d cells: %q", size, w, l)
			}
		}
	}
}

func TestLargestDiagramIsDrawn(t *testing.T) {
	t.Parallel()
	d := reviewapi.Diagram{Title: "Large"}
	for i := range 60 {
		d.Nodes = append(d.Nodes, reviewapi.Node{Label: fmt.Sprintf("n%02d", i)})
	}
	for i := range 150 {
		d.Edges = append(d.Edges, reviewapi.Edge{From: i % 60, To: (i + 1 + i/60) % 60, Label: "edge"})
	}
	m, _ := drawn(d, 400, 30)
	for i := range d.Nodes {
		m.Describe(i)
		resize(m, 400, 30)
		if got := ansi.Strip(m.View(plain())); !strings.Contains(got, fmt.Sprintf(" n%02d ", i)) || !strings.Contains(got, "┏") || !strings.Contains(got, "┛") {
			t.Fatalf("node %d has no whole box:\n%s", i, got)
		}
	}
}

func TestNodesShowMarksAndFiles(t *testing.T) {
	t.Parallel()
	var m diagramview.Nodes
	m.Show([]reviewapi.Node{{Label: "server", Change: "modified", Files: []int{1, 2}}, {Label: "one", Files: []int{0}}, {Label: "none"}})
	m.Move(1)
	m.Resize(4)
	want := []string{"  ~ server         2 files", "▸   one             1 file", "    none                  ", strings.Repeat(" ", 26)}
	if got := strings.Split(ansi.Strip(m.View(plain(), 26, theme.CursorActive)), "\n"); !slices.Equal(got, want) {
		t.Errorf("View =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSelectedNodeIsShownWithAHeavyBorder(t *testing.T) {
	t.Parallel()
	d := chain(12)
	m, _ := drawn(d, 40, 8)
	for _, at := range []int{0, 11, 5} {
		m.Describe(at)
		resize(m, 40, 8)
		got := ansi.Strip(m.View(plain()))
		_, inside, _ := strings.Cut(got, "┏")
		_, inside, _ = strings.Cut(inside, "\n")
		_, inside, _ = strings.Cut(inside, d.Nodes[at].Label[:1])
		if !strings.HasPrefix(inside, d.Nodes[at].Label[1:]+" ") || strings.Count(got, "┏") != 1 || strings.Count(got, "┛") != 1 {
			t.Errorf("node %d is not the one whole box with a heavy border:\n%s", at, got)
		}
	}
}

func TestNodesHaveTheColourOfTheirChange(t *testing.T) {
	t.Parallel()
	dark := theme.New(cells.Meter{}, theme.Dark)
	for change, style := range map[string]lipgloss.Style{"added": dark.Plus, "removed": dark.Minus, "modified": dark.Changed} {
		var m diagramview.Drawing
		m.Show(pair(reviewapi.Node{Label: "same"}, reviewapi.Node{Label: "日本", Change: change}, reviewapi.Edge{}))
		resize(&m, 60, 8)
		sign := map[string]string{"added": "+", "removed": "-", "modified": "~"}[change]
		if got := m.View(dark); !strings.Contains(got, style.Render(" "+sign+" 日本 ")) {
			t.Errorf("the %s node has another colour:\n%q", change, got)
		}
	}
}

func TestArrowsHaveTheColourOfTheirChange(t *testing.T) {
	t.Parallel()
	dark := theme.New(cells.Meter{}, theme.Dark)
	d := reviewapi.Diagram{Nodes: []reviewapi.Node{{Label: "from"}}}
	want := map[string]lipgloss.Style{"one": dark.Plus, "two": dark.Minus, "three": dark.Changed, "four": dark.Text}
	for i, to := range []struct{ label, change string }{{"one", "added"}, {"two", "removed"}, {"three", "modified"}, {"four", ""}} {
		d.Nodes = append(d.Nodes, reviewapi.Node{Label: to.label})
		d.Edges = append(d.Edges, reviewapi.Edge{To: i + 1, Change: to.change})
	}
	var m diagramview.Drawing
	m.Show(d)
	resize(&m, 80, 40)
	for line := range strings.SplitSeq(m.View(dark), "\n") {
		before, after, found := strings.Cut(line, "▶")
		if !found {
			continue
		}
		label := strings.Trim(ansi.Strip(after), "│ ")
		colour, _, _ := strings.Cut(want[label].Render("x"), "x")
		got := ""
		if at := strings.LastIndex(before, "\x1b"); at >= 0 {
			got, _, _ = strings.Cut(before[at:], "m")
			got = strings.TrimSuffix(got+"m", "\x1b[m")
		}
		if got != colour {
			t.Errorf("the arrow to %q has the style %q, want %q", label, got, colour)
		}
		delete(want, label)
	}
	if len(want) > 0 {
		t.Errorf("no arrow points at %v", slices.Collect(maps.Keys(want)))
	}
}

func TestSelectedNodeStaysInViewWhenTheSizeChanges(t *testing.T) {
	t.Parallel()
	d := chain(12)
	m, _ := drawn(d, 200, 20)
	m.Describe(0)
	resize(m, 200, 20)
	m.Describe(6)
	resize(m, 200, 20)
	resize(m, 30, 8)
	if got := ansi.Strip(m.View(plain())); !strings.Contains(got, d.Nodes[6].Label) || !strings.Contains(got, "┏") || !strings.Contains(got, "┛") {
		t.Errorf("the selected node is not whole in the smaller drawing:\n%s", got)
	}
}

func TestScrollingWhileALayoutRunsIsKept(t *testing.T) {
	t.Parallel()
	m, _ := drawn(chain(12), 40, 8)
	m.Describe(0)
	resize(m, 40, 8)
	m.Resize(diagramview.Surface{}, 50, 8)
	plan, ok := m.Wanted()
	if !ok {
		t.Fatal("no layout is wanted for another width")
	}
	m.Sideways(20)
	before := m.View(plain())
	m.Place(diagramview.Arrange(t.Context(), plan))
	m.Resize(diagramview.Surface{}, 50, 8)
	if got := m.View(plain()); got != before {
		t.Errorf("the drawing moved from\n%s\nto\n%s", ansi.Strip(before), ansi.Strip(got))
	}
}

func TestBoxesFitCharactersOfSeveralCodePoints(t *testing.T) {
	t.Parallel()
	meter := cells.GraphemeMeter()
	for _, label := range []string{"किताब", "नमस्ते", "தமிழ்", "\U00001100\U00001161\U000011A8"} {
		var m diagramview.Drawing
		m.Show(reviewapi.Diagram{Nodes: []reviewapi.Node{{Label: label}}})
		resizeWith(&m, diagramview.Surface{Meter: meter}, 60, 8)
		rows := strings.Split(ansi.Strip(m.View(theme.New(meter, theme.NoColor))), "\n")
		top, middle := strings.TrimRight(rows[0], " "), strings.TrimRight(rows[1], " ")
		if meter.Width(top) != meter.Width(middle) || !strings.Contains(middle, "│ "+label+" │") {
			t.Errorf("the box of %q is\n%s\n%s", label, top, middle)
		}
	}
}

func TestNodeSelectedAfterScrollingIsShownByTheNextLayout(t *testing.T) {
	t.Parallel()
	lost := 0
	for seed := range uint64(100) {
		r := rand.New(rand.NewPCG(seed, 0))
		d := randomDiagram(r, 8, 9)
		m, _ := drawn(d, 150, 12)
		m.Describe(0)
		resize(m, 150, 12)
		m.Resize(diagramview.Surface{}, 60, 12)
		plan, _ := m.Wanted()
		m.Move(1)
		m.Describe(7)
		m.Resize(diagramview.Surface{}, 60, 12)
		m.Place(diagramview.Arrange(t.Context(), plan))
		m.Resize(diagramview.Surface{}, 60, 12)
		if got := ansi.Strip(m.View(plain())); !strings.Contains(got, "┏") || !strings.Contains(got, "┛") {
			lost++
		}
	}
	if lost > 0 {
		t.Errorf("the selected box is not whole in %d of 100 drawings", lost)
	}
}

func TestLabelsStayApartFromTheirLine(t *testing.T) {
	t.Parallel()
	d := pair(reviewapi.Node{Label: "alpha"}, reviewapi.Node{Label: "beta"}, reviewapi.Edge{Label: "sends the request with a deadline", Change: "added"})
	touching := regexp.MustCompile("─[a-z+]|[a-z+]─")
	for _, width := range []int{100, 56, 46, 36} {
		if _, got := drawn(d, width, 14); touching.MatchString(got) {
			t.Errorf("at %d cells the label touches its line:\n%s", width, got)
		}
	}
}

func TestScrollingBeforeTheFirstLayoutKeepsTheSelectionShown(t *testing.T) {
	t.Parallel()
	var m diagramview.Drawing
	m.Show(chain(12))
	m.Describe(11)
	m.Resize(diagramview.Surface{}, 40, 8)
	plan, _ := m.Wanted()
	m.Move(1)
	m.Place(diagramview.Arrange(t.Context(), plan))
	m.Resize(diagramview.Surface{}, 40, 8)
	if got := ansi.Strip(m.View(plain())); !strings.Contains(got, "┏") || !strings.Contains(got, "┛") {
		t.Errorf("the selected box is not shown:\n%s", got)
	}
}

func TestAccentAtTheStartOfALabelIsDrawn(t *testing.T) {
	t.Parallel()
	label := "\xcc\x81abc"
	if _, got := drawn(reviewapi.Diagram{Nodes: []reviewapi.Node{{Label: label}}}, 40, 8); !strings.Contains(got, label) {
		t.Errorf("the accent is missing:\n%s", got)
	}
}

func TestMessageIsShownWithALongNote(t *testing.T) {
	t.Parallel()
	d := chain(2)
	d.Note = strings.Repeat("a long note ", 40)
	var m diagramview.Drawing
	m.Show(d)
	m.Resize(diagramview.Surface{}, 60, 8)
	if got := ansi.Strip(m.View(plain())); !strings.Contains(got, "Drawing…") {
		t.Errorf("no message:\n%s", got)
	}
}

func TestFailureIsGoneWhileANewLayoutRuns(t *testing.T) {
	t.Parallel()
	var m diagramview.Drawing
	m.Show(chain(2))
	m.Resize(diagramview.Surface{}, 60, 8)
	m.Wanted()
	m.Place(diagramview.Chart{}, errors.New("no"))
	m.Resize(diagramview.Surface{}, 70, 8)
	if got := ansi.Strip(m.View(plain())); strings.Contains(got, "could not be drawn") {
		t.Errorf("the old failure is shown:\n%s", got)
	}
}

func TestSignsWithoutACellAreDrawnAsWritten(t *testing.T) {
	t.Parallel()
	label := "a" + string(rune(0x600)) + "b"
	var m diagramview.Drawing
	m.Show(reviewapi.Diagram{Nodes: []reviewapi.Node{{Label: label}}})
	resizeWith(&m, diagramview.Surface{Meter: cells.GraphemeMeter()}, 40, 8)
	if got := ansi.Strip(m.View(plain())); !strings.Contains(got, label) {
		t.Errorf("the label is changed: %q", strings.Split(got, "\n")[1])
	}
}

func TestWrappedLabelKeepsItsSpaces(t *testing.T) {
	t.Parallel()
	_, got := drawn(pair(reviewapi.Node{Label: "alpha"}, reviewapi.Node{Label: "beta"}, reviewapi.Edge{Label: "foo    bar baz"}), 34, 10)
	if !strings.Contains(got, "foo    ") {
		t.Errorf("the spaces are gone:\n%s", got)
	}
}

func TestLabelsWrapSoThatTheDrawingFits(t *testing.T) {
	t.Parallel()
	d := pair(reviewapi.Node{Label: "alpha"}, reviewapi.Node{Label: "beta"}, reviewapi.Edge{Label: "sends the request with a deadline"})
	if _, got := drawn(d, 46, 10); !strings.Contains(got, "│ alpha ├") || !strings.Contains(got, "│ beta │") || strings.Contains(got, "more") {
		t.Errorf("the drawing does not fit 46 cells:\n%s", got)
	}
}

func TestLabelKeepsItsNoBreakSpace(t *testing.T) {
	t.Parallel()
	label := "aaaaaaaa" + string(rune(0xa0)) + "bbbbbbbb"
	if _, got := drawn(pair(reviewapi.Node{Label: label}, reviewapi.Node{Label: "other"}, reviewapi.Edge{}), 24, 12); !strings.Contains(got, label) {
		t.Errorf("the label is broken:\n%s", got)
	}
}

func TestOnlyRemovedEdgesAreDotted(t *testing.T) {
	t.Parallel()
	for change, dotted := range map[string]bool{"removed": true, "added": false, "": false} {
		_, got := drawn(pair(reviewapi.Node{Label: "a"}, reviewapi.Node{Label: "b"}, reviewapi.Edge{Change: change}), 60, 8)
		if strings.Contains(got, "┄") != dotted {
			t.Errorf("the edge with change %q is\n%s", change, got)
		}
	}
}
