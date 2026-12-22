//go:build darwin

// Package diagram_test checks how the terminal UI shows the agent's diagrams: drawn at full size with box
// characters and change signs, scrolled in both directions, and with a list of nodes that opens files.
package diagram_test

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	keyRight      = "\x1b[C"
	diagramsShown = "[2 Diagrams"
	filesShown    = "[1 Files"
	signs         = "+-~"
)

func TestDiagramShowsBoxesAndChangeSigns(t *testing.T) {
	t.Parallel()
	const removedEdge = "drops"
	labels := []string{"Kettle", "Thé 茶", "Strainer", "Saucer", "Spoon", "Sugar", "Milk", "Lemon", "Biscuit", "Tray", "Table", "Guest"}
	marks := map[string]string{"Lemon": "+", "Strainer": "~"}
	const seed = `{"diagrams":[{"title":"Tea service","nodes":[
		{"id":"kettle","label":"Kettle"},
		{"id":"tea","label":"Thé 茶"},
		{"id":"strainer","label":"Strainer","change":"modified"},
		{"id":"saucer","label":"Saucer","files":["a.txt"]},
		{"id":"spoon","label":"Spoon"},
		{"id":"sugar","label":"Sugar"},
		{"id":"milk","label":"Milk"},
		{"id":"lemon","label":"Lemon","change":"added"},
		{"id":"biscuit","label":"Biscuit"},
		{"id":"tray","label":"Tray"},
		{"id":"table","label":"Table"},
		{"id":"guest","label":"Guest"}],
	"edges":[
		{"from":"kettle","to":"tea"},{"from":"kettle","to":"strainer"},{"from":"tea","to":"saucer"},{"from":"strainer","to":"saucer"},
		{"from":"saucer","to":"spoon"},{"from":"saucer","to":"sugar"},{"from":"saucer","to":"milk"},{"from":"saucer","to":"lemon"},
		{"from":"spoon","to":"biscuit"},{"from":"sugar","to":"biscuit"},{"from":"milk","to":"biscuit"},{"from":"lemon","to":"biscuit"},
		{"from":"biscuit","to":"tray"},{"from":"tray","to":"table","label":"carries"},
		{"from":"table","to":"guest","label":"` + removedEdge + `","change":"removed"}]}]}`
	terminal := review(t, support.TerminalOptions{Columns: 400, Rows: 120}, seed, "NO_COLOR=1")
	screen := terminal.WaitFor("every node's label in a box", boxed(labels...))

	var drawing image.Rectangle
	var boxes []image.Rectangle
	for _, label := range labels {
		box, _ := findBoxed(screen, label)
		boxes = append(boxes, box)
		drawing = drawing.Union(box)
		if got := signsIn(region(screen, box)); got != marks[label] {
			t.Errorf("the box of %q carries the signs %q, want %q:\n%s", label, got, marks[label], region(screen, box))
		}
	}
	var labelled image.Rectangle
	for y := drawing.Min.Y; y < drawing.Max.Y; y++ {
		for _, span := range spans(screen, y, removedEdge) {
			if span.In(drawing) {
				labelled = span
			}
		}
	}
	if labelled.Empty() {
		t.Fatalf("the drawing does not show the edge label %q; screen:\n%s", removedEdge, screen)
	}
	checkEdgeSigns(t, screen, drawing, boxes, labelled)
}

func TestLargeDiagramsScrollAtFullSize(t *testing.T) {
	t.Parallel()
	const links, targets = 40, 30
	var chain, chained, fanned []string
	for n := range links {
		chain = append(chain, fmt.Sprintf(`{"id":"n%d","label":"link %02d"}`, n+1, n+1))
		if n > 0 {
			chained = append(chained, fmt.Sprintf(`{"from":"n%d","to":"n%d"}`, n, n+1))
		}
	}
	fan := []string{`{"id":"hub","label":"hub"}`}
	for n := range targets {
		fan = append(fan, fmt.Sprintf(`{"id":"n%d","label":"leaf %02d"}`, n+1, n+1))
		fanned = append(fanned, fmt.Sprintf(`{"from":"hub","to":"n%d"}`, n+1))
	}
	seed := fmt.Sprintf(`{"diagrams":[{"title":"Chain","nodes":[%s],"edges":[%s]},{"title":"Fan","nodes":[%s],"edges":[%s]}]}`,
		strings.Join(chain, ","), strings.Join(chained, ","), strings.Join(fan, ","), strings.Join(fanned, ","))
	narrow := support.TerminalOptions{Columns: 100, Rows: 30}
	terminal := review(t, narrow, seed)

	atNarrow := terminal.WaitFor("the first two boxes of the chain", boxed("link 01", "link 02"))
	lastLink := boxed(fmt.Sprintf("link %02d", links))
	if lastLink(atNarrow) {
		t.Errorf("the last box of the chain shows before any scrolling at %d columns:\n%s", narrow.Columns, atNarrow)
	}
	terminal.Resize(200, narrow.Rows)
	atWide := terminal.WaitFor("the chain drawn past column 100", func(s support.Screen) bool {
		return boxed("link 01", "link 02")(s) && drawsPast(s, narrow.Columns)
	})
	if narrowStart, wideStart := startOfChain(atNarrow), startOfChain(atWide); narrowStart != wideStart {
		t.Errorf("the first two boxes at 100 columns:\n%s\nat 200 columns:\n%s\nwant no difference", narrowStart, wideStart)
	}
	terminal.Resize(narrow.Columns, narrow.Rows)
	terminal.WaitFor("the start of the chain at 100 columns again", func(s support.Screen) bool {
		return startOfChain(s) == startOfChain(atNarrow)
	})
	scroll(terminal, keyRight, "the last box of the chain", lastLink)

	terminal.Send("d")
	terminal.WaitFor("the second diagram", func(s support.Screen) bool {
		return s.Contains("Fan") && s.Contains("leaf 01") && !s.Contains("link")
	})
	terminal.Send(support.KeyTab)
	scroll(terminal, support.KeyDown, "the last target of the hub", boxed(fmt.Sprintf("leaf %02d", targets)))
}

func TestDiagramNodesOpenTheirFiles(t *testing.T) {
	t.Parallel()
	const seed = `{"steps":[{"title":"S","files":["d.txt","b.txt"]}],
	"diagrams":[
	{"title":"Flow","note":"<i>how</i>","nodes":[
		{"id":"m","label":"<b>M</b>","note":"<i>n</i>"},
		{"id":"one","label":"One","files":["a.txt"]},
		{"id":"three","label":"Three","files":["c.txt","b.txt","d.txt"]}],
	 "edges":[{"from":"one","to":"three","label":"<script>x</script>"},{"from":"three","to":"m"},{"from":"m","to":"one","label":"back"}]},
	{"title":"Second","nodes":[{"id":"x","label":"X","files":["c.txt"]}],"edges":[]}]}`
	terminal := review(t, support.TerminalOptions{Columns: 160}, seed)

	terminal.WaitFor("the first diagram with the list focused", func(s support.Screen) bool {
		return s.Contains(diagramsShown) && s.Contains("Flow") && strings.Contains(cursorRow(s), "M")
	})
	moveDownTo(terminal, "One")
	terminal.Send(support.KeyEnter)
	terminal.WaitFor("the diff of a.txt alone", showsDiff("a.txt"))

	terminal.Send("2")
	terminal.WaitFor("the diagram again after 2", func(s support.Screen) bool {
		return s.Contains(diagramsShown) && s.Contains("Three") && cursorRow(s) != ""
	})
	moveDownTo(terminal, "Three")
	terminal.Send(support.KeyEnter)
	terminal.WaitFor("the three files of the node over the diagram", func(s support.Screen) bool {
		return s.Contains(diagramsShown) && s.Contains("b.txt") && s.Contains("c.txt") && s.Contains("d.txt")
	})
	moveDownTo(terminal, "b.txt")
	terminal.Send(support.KeyEnter)
	terminal.WaitFor("the diff of b.txt alone", showsDiff("b.txt"))
}

// changedLines is the changed line of each file in the review.
var changedLines = map[string]string{"a.txt": "assam steeps", "b.txt": "bancha steeps", "c.txt": "ceylon steeps", "d.txt": "darjeeling steeps"}

// showsDiff reports whether the files view shows the changed line of one file and of no other.
func showsDiff(want string) func(support.Screen) bool {
	return func(s support.Screen) bool {
		for name, line := range changedLines {
			if s.Contains(line) != (name == want) {
				return false
			}
		}
		return s.Contains(filesShown)
	}
}

// review starts a review of changedLines with a seed and shows it on a terminal.
func review(t *testing.T, options support.TerminalOptions, seed string, env ...string) *support.Terminal {
	t.Helper()
	w := support.NewWorld(t)
	for name := range changedLines {
		w.Write(name, "water\n")
	}
	w.Commit("base")
	for name, line := range changedLines {
		w.Write(name, "water\n"+line+"\n")
	}
	w.Env = env
	binary := support.BuildCurrent(t)
	w.Start(binary, "uncommitted", "--seed", w.SeedFile("seed.json", seed))
	return w.StartTerminal(options, binary, "attach")
}

// checkEdgeSigns looks at the drawing outside its boxes, where the only signs are those of the removed edge,
// next to its label. A sign elsewhere marks a part that did not change.
func checkEdgeSigns(t *testing.T, s support.Screen, drawing image.Rectangle, boxes []image.Rectangle, label image.Rectangle) {
	t.Helper()
	near := image.Rect(label.Min.X-8, label.Min.Y-1, label.Max.X+8, label.Max.Y+1)
	marked := false
	for y := drawing.Min.Y; y < drawing.Max.Y; y++ {
		for x := drawing.Min.X; x < drawing.Max.X; x++ {
			at := image.Pt(x, y)
			sign := signsIn(textAt(s, at))
			if sign == "" || inAny(at, boxes) {
				continue
			}
			if sign == "-" && at.In(near) {
				marked = true
				continue
			}
			t.Errorf("column %d of row %d carries %q outside the boxes and away from the removed edge's label", x, y, sign)
		}
	}
	if !marked {
		t.Errorf("no - stands next to the removed edge's label; around it:\n%s", region(s, near.Intersect(drawing)))
	}
}

func inAny(at image.Point, boxes []image.Rectangle) bool {
	return slices.ContainsFunc(boxes, at.In)
}

func signsIn(text string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(signs, r) {
			return r
		}
		return -1
	}, text)
}

func boxed(labels ...string) func(support.Screen) bool {
	return func(s support.Screen) bool {
		for _, label := range labels {
			if _, found := findBoxed(s, label); !found {
				return false
			}
		}
		return true
	}
}

// drawsPast reports whether a box of the chain stands beyond a column.
func drawsPast(s support.Screen, column int) bool {
	for y := range s.Cells {
		for _, span := range spans(s, y, "link") {
			if _, found := boxAround(s, span); found && span.Min.X > column {
				return true
			}
		}
	}
	return false
}

func startOfChain(s support.Screen) string {
	first, _ := findBoxed(s, "link 01")
	second, _ := findBoxed(s, "link 02")
	return region(s, first.Union(second))
}

// scroll sends key until the screen meets condition. The drawing stops at its end, so a burst of keys cannot
// scroll past what stands there.
func scroll(terminal *support.Terminal, key, what string, condition func(support.Screen) bool) {
	const limit, burst = 1000, 4
	for range limit {
		before := terminal.Screen()
		if condition(before) {
			return
		}
		terminal.Send(strings.Repeat(key, burst))
		terminal.WaitFor(what+", or a change on the way there", func(s support.Screen) bool {
			return condition(s) || s.String() != before.String()
		})
	}
	terminal.WaitFor(what, condition)
}

// cursorRow is the row at the cursor of the list or box that has the focus, up to that panel's edge.
func cursorRow(s support.Screen) string {
	_, row, _ := strings.Cut(s.String(), "▸")
	row, _, _ = strings.Cut(row, "\n")
	row, _, _ = strings.Cut(row, "│")
	return row
}

func moveDownTo(terminal *support.Terminal, text string) {
	const limit = 10
	for range limit {
		before := cursorRow(terminal.Screen())
		if strings.Contains(before, text) {
			return
		}
		terminal.Send(support.KeyDown)
		terminal.WaitFor("the cursor on another row after Down, on the way to "+text, func(s support.Screen) bool {
			row := cursorRow(s)
			return row != "" && row != before
		})
	}
	terminal.WaitFor("the cursor at "+text, func(s support.Screen) bool { return strings.Contains(cursorRow(s), text) })
}
