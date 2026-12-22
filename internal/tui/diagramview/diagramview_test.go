package diagramview_test

import (
	"fmt"
	"maps"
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

func drawn(d reviewapi.Diagram, width, height int) (*diagramview.Drawing, string) {
	var m diagramview.Drawing
	m.Show(d)
	m.Resize(cells.Meter{}, width, height)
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
		m.Resize(cells.Meter{}, size[0], size[1])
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
		d.Nodes = append(d.Nodes, reviewapi.Node{Label: strings.Repeat("\u202e", 32) + fmt.Sprintf("n%02d", i)})
	}
	for i := range 150 {
		d.Edges = append(d.Edges, reviewapi.Edge{From: i % 60, To: (i + 1 + i/60) % 60, Label: strings.Repeat("\u202e", 33)})
	}
	m, _ := drawn(d, 400, 30)
	for i := range d.Nodes {
		m.Describe(i)
		m.Resize(cells.Meter{}, 400, 30)
		if got := ansi.Strip(m.View(plain())); !strings.Contains(got, fmt.Sprintf("n%02d ┃", i)) {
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
		m.Resize(cells.Meter{}, 40, 8)
		got := ansi.Strip(m.View(plain()))
		_, inside, _ := strings.Cut(got, "┃")
		inside, _, _ = strings.Cut(inside, "┃")
		if strings.TrimSpace(inside) != d.Nodes[at].Label || strings.Count(got, "┏") != 1 || strings.Count(got, "┛") != 1 {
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
		m.Resize(cells.Meter{}, 60, 8)
		sign := map[string]string{"added": "+", "removed": "-", "modified": "~"}[change]
		if got := m.View(dark); !strings.Contains(got, style.Render("│ "+sign+" 日本 │")) {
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
	m.Resize(cells.Meter{}, 80, 20)
	for line := range strings.SplitSeq(m.View(dark), "\n") {
		before, after, found := strings.Cut(line, "►")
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
	m.Resize(cells.Meter{}, 200, 20)
	m.Describe(6)
	m.Resize(cells.Meter{}, 200, 20)
	m.Resize(cells.Meter{}, 30, 8)
	if got := ansi.Strip(m.View(plain())); !strings.Contains(got, d.Nodes[6].Label) || !strings.Contains(got, "┏") || !strings.Contains(got, "┛") {
		t.Errorf("the selected node is not whole in the smaller drawing:\n%s", got)
	}
}
