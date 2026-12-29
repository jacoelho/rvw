package diagramview_test

import (
	"image"
	"image/color"
	"image/draw"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diagramview"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

var (
	pixels = image.Pt(17, 33)
	ink    = theme.Dark.Ink(color.Black)
	corner = image.Pt(5, 3) // of the panel on the screen
)

func resizePicture(m *diagramview.Drawing, width, height int) {
	resizeWith(m, diagramview.Surface{Cell: pixels, Ink: ink}, width, height)
}

func painted(d reviewapi.Diagram, width, height int) *diagramview.Drawing {
	var m diagramview.Drawing
	m.Show(d)
	resizePicture(&m, width, height)
	return &m
}

// screenshot returns the pixels that the terminal shows, transparent where there is no picture.
func screenshot(t *testing.T, m *diagramview.Drawing) *image.RGBA {
	t.Helper()
	shot := image.NewRGBA(image.Rect(0, 0, 220*pixels.X, 80*pixels.Y))
	for _, im := range m.Images(corner) {
		if got, want := im.Image.Bounds().Size(), image.Pt(im.Width*pixels.X, im.Height*pixels.Y); got != want {
			t.Fatalf("a picture of %v pixels is shown in %v", got, want)
		}
		if im.Width > 297 || im.Height > 297 {
			t.Fatalf("a picture has %dx%d cells, more than the Kitty protocol can number", im.Width, im.Height)
		}
		at := image.Pt(im.X*pixels.X, im.Y*pixels.Y)
		clip := image.Rect(im.Clip.Min.X*pixels.X, im.Clip.Min.Y*pixels.Y, im.Clip.Max.X*pixels.X, im.Clip.Max.Y*pixels.Y)
		on := image.Rectangle{Min: at, Max: at.Add(im.Image.Bounds().Size())}.Intersect(clip)
		draw.Draw(shot, on, im.Image, im.Image.Bounds().Min.Add(on.Min.Sub(at)), draw.Src)
	}
	return shot
}

// extent returns the smallest rectangle around the pixels that have a colour, and any drawn pixel for nil.
func extent(shot *image.RGBA, of color.Color) image.Rectangle {
	var out image.Rectangle
	for y := range shot.Rect.Dy() {
		for x := range shot.Rect.Dx() {
			if c := shot.RGBAAt(x, y); of == nil && c.A != 0 || of != nil && c == of {
				out = out.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return out
}

func TestPictureShowsARingAroundEachSelectedNode(t *testing.T) {
	t.Parallel()
	m := painted(chain(12), 60, 20)
	seen := map[image.Rectangle]bool{}
	for _, at := range []int{0, 11, 5} {
		m.Describe(at)
		resizePicture(m, 60, 20)
		ring := extent(screenshot(t, m), ink.Accent)
		if ring.Dx() < 3*pixels.X || ring.Dy() < pixels.Y {
			t.Errorf("the ring around node %d is %v, want one around a label", at, ring)
		}
		seen[ring] = true
	}
	if len(seen) < 2 {
		t.Errorf("the ring is at %v for every node", seen)
	}
}

func TestPictureStaysInItsPanelBelowTheNote(t *testing.T) {
	t.Parallel()
	d := chain(30)
	d.Note = "What this shows."
	m := painted(d, 60, 12)
	noteRows, legendRows := 2, 1
	want := image.Rect(corner.X*pixels.X, (corner.Y+noteRows)*pixels.Y, (corner.X+60)*pixels.X, (corner.Y+12-legendRows)*pixels.Y)
	if got := extent(screenshot(t, m), nil); got.Min != want.Min || got.Max.X != want.Max.X || got.Max.Y > want.Max.Y {
		t.Errorf("the picture covers %v, want it from %v and within %v", got, want.Min, want)
	}
	for range 40 {
		m.Sideways(8)
		m.Move(1)
		if got := extent(screenshot(t, m), nil); !got.In(image.Rect(want.Min.X, corner.Y*pixels.Y, want.Max.X, want.Max.Y)) {
			t.Fatalf("after scrolling the picture covers %v, outside its panel", got)
		}
	}
}

func TestPictureHasTheColoursOfTheChanges(t *testing.T) {
	t.Parallel()
	for change, want := range map[string]color.RGBA{"added": ink.Plus, "removed": ink.Minus, "modified": ink.Changed} {
		node := painted(pair(reviewapi.Node{Label: "a"}, reviewapi.Node{Label: "b", Change: change}, reviewapi.Edge{}), 80, 20)
		edge := painted(pair(reviewapi.Node{Label: "a"}, reviewapi.Node{Label: "b"}, reviewapi.Edge{Change: change}), 80, 20)
		for part, m := range map[string]*diagramview.Drawing{"node": node, "edge": edge} {
			shot := screenshot(t, m)
			for _, c := range []color.RGBA{ink.Plus, ink.Minus, ink.Changed} {
				if found := !extent(shot, c).Empty(); found != (c == want) {
					t.Errorf("a picture of a %s %s has the colour %v: %t", change, part, c, found)
				}
			}
		}
	}
}

func TestPictureFitsAPanelThatOnlyWrappedLabelsFit(t *testing.T) {
	t.Parallel()
	m := painted(pair(
		reviewapi.Node{Label: "browser window", Change: "removed"}, reviewapi.Node{Label: "review session", Change: "added"}, reviewapi.Edge{},
	), 40, 20)
	right := 0
	for _, im := range m.Images(corner) {
		right = max(right, im.X+im.Width)
	}
	if want := corner.X + 40; right > want {
		t.Errorf("the picture ends at column %d, want at most %d", right, want)
	}
}

// boxOf returns the size of the ring around a node with a label.
func boxOf(t *testing.T, label string, width int) image.Point {
	t.Helper()
	m := painted(pair(reviewapi.Node{Label: label}, reviewapi.Node{Label: "other"}, reviewapi.Edge{}), width, 40)
	m.Describe(0)
	resizePicture(m, width, 40)
	return extent(screenshot(t, m), ink.Accent).Size()
}

func TestPictureKeepsTheSpacesOfAWrappedLabel(t *testing.T) {
	t.Parallel()
	unbroken := "aaaaaaaa" + string(rune(0xa0)) + "bbbbbbbb"
	if got, want := boxOf(t, unbroken, 30).Y, boxOf(t, unbroken, 200).Y; got != want {
		t.Errorf("a label with a no-break space has a box %d pixels high, want one line in %d", got, want)
	}
	if many, one := boxOf(t, "foo      bar bazbaz", 28), boxOf(t, "foo bar bazbaz", 28); many == one {
		t.Errorf("six spaces take as much room as one: %v", many)
	}
}

func TestSelectedNodeKeepsTheColourOfItsChange(t *testing.T) {
	t.Parallel()
	m := painted(pair(reviewapi.Node{Label: "one", Change: "added"}, reviewapi.Node{Label: "two"}, reviewapi.Edge{}), 80, 20)
	border := extent(screenshot(t, m), ink.Plus)
	m.Describe(0)
	resizePicture(m, 80, 20)
	if got := extent(screenshot(t, m), ink.Plus); got != border {
		t.Errorf("the box in the colour of an addition covers %v when selected, want %v", got, border)
	}
}

func TestSelectedNodeShowsWhenTextTurnsIntoAPicture(t *testing.T) {
	t.Parallel()
	var m diagramview.Drawing
	m.Show(chain(20))
	resizeWith(&m, diagramview.Surface{}, 30, 12)
	m.Describe(19)
	resizeWith(&m, diagramview.Surface{}, 30, 12)
	m.Home()
	resizePicture(&m, 30, 12)
	if extent(screenshot(t, &m), ink.Accent).Empty() {
		t.Error("the picture does not show the selected node")
	}
}

func TestPictureShowsTheWholeRingAfterScrolling(t *testing.T) {
	t.Parallel()
	d := reviewapi.Diagram{Nodes: []reviewapi.Node{{Label: "root"}}}
	for i := 1; i <= 8; i++ {
		d.Nodes = append(d.Nodes, reviewapi.Node{Label: "leaf"})
		d.Edges = append(d.Edges, reviewapi.Edge{To: i})
	}
	m := painted(d, 80, 10)
	height := func(node int) int {
		m.Describe(node)
		resizePicture(m, 80, 10)
		return extent(screenshot(t, m), ink.Accent).Dy()
	}
	want := height(1)
	for i := 2; i <= 8; i++ {
		if got := height(i); got != want {
			t.Errorf("the ring of node %d shows %d pixels of its height, that of node 1 shows %d", i, got, want)
		}
	}
}

func TestViewLeavesRoomForThePicture(t *testing.T) {
	t.Parallel()
	m := painted(chain(3), 80, 20)
	lines := strings.Split(ansi.Strip(m.View(plain())), "\n")
	if len(lines) != 20 {
		t.Fatalf("View has %d lines, want 20", len(lines))
	}
	for _, line := range lines {
		if line != strings.Repeat(" ", 80) {
			t.Errorf("View has the line %q under the picture", line)
		}
	}
}

func TestDiagramIsTextWhereAPictureCannotShowIt(t *testing.T) {
	t.Parallel()
	latin := pair(reviewapi.Node{Label: "from"}, reviewapi.Node{Label: "to"}, reviewapi.Edge{})
	_, got := drawn(latin, 80, 20)
	if !strings.Contains(got, "from") {
		t.Errorf("a terminal without pictures shows\n%s", got)
	}
	m := painted(pair(reviewapi.Node{Label: "日本語"}, reviewapi.Node{Label: "to"}, reviewapi.Edge{}), 80, 20)
	if got := ansi.Strip(m.View(plain())); len(m.Images(corner)) != 0 || !strings.Contains(got, "日本語") {
		t.Errorf("a label that no font can draw gives %d pictures and the text\n%s", len(m.Images(corner)), got)
	}
}

func TestDiagramIsTextWhenItsPictureIsTooLarge(t *testing.T) {
	t.Parallel()
	var m diagramview.Drawing
	m.Show(chain(12))
	resizeWith(&m, diagramview.Surface{Cell: pixels.Mul(20), Ink: ink}, 80, 20)
	if got := ansi.Strip(m.View(plain())); len(m.Images(corner)) != 0 || !strings.Contains(got, "┌") {
		t.Errorf("a diagram too large for a picture gives %d pictures and the text\n%s", len(m.Images(corner)), got)
	}
}

func TestDiagramWithOverlappingPartsIsDrawn(t *testing.T) {
	t.Parallel()
	crowded := func(seed uint64) reviewapi.Diagram { return randomDiagram(rand.New(rand.NewPCG(seed, 2)), 12, 40) }
	if _, got := drawn(crowded(7), 100, 30); !strings.Contains(got, "┌") {
		t.Errorf("a crowded diagram is not drawn as text:\n%s", got)
	}
	if m := painted(crowded(9), 100, 30); len(m.Images(corner)) == 0 {
		t.Errorf("a crowded diagram is not a picture:\n%s", ansi.Strip(m.View(plain())))
	}
}

func TestSelectingKeepsThePicturesThatTheTerminalHas(t *testing.T) {
	t.Parallel()
	m := painted(chain(3), 120, 30)
	m.Describe(0)
	resizePicture(m, 120, 30)
	before := m.Images(corner)
	m.Describe(1)
	resizePicture(m, 120, 30)
	after := m.Images(corner)
	if len(before) != 2 || len(after) != 2 || before[0].Image != after[0].Image || before[1].Image == after[1].Image {
		t.Errorf("selecting another node changes %d pictures to %d, want only that of the ring to change", len(before), len(after))
	}
}

func BenchmarkLargestPicture(b *testing.B) {
	d := randomDiagram(rand.New(rand.NewPCG(1, 2)), 60, 150)
	for b.Loop() {
		if m := painted(d, 100, 30); len(m.Images(corner)) == 0 {
			b.Fatal("the largest diagram is not a picture")
		}
	}
}
