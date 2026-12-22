//go:build darwin

// Package layout_test checks how the terminal UI fits its layout, its colours and its key hints to the
// terminal it runs in.
package layout_test

import (
	"image/color"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	listHint = "enter go to diff"
	diffHint = "tab list"
)

func TestSideBySideFollowsWidth(t *testing.T) {
	t.Parallel()
	w := support.NewWorld(t)
	w.Write("kettle.txt", "tea\nboils slowly\nwhistles softly\ncups\n")
	w.Commit("base")
	w.Write("kettle.txt", "tea\nboils at once\nwhistles loudly\ncups\n")
	terminal := attach(t, w, support.TerminalOptions{Columns: 200})
	changes := [][2]string{{"boils slowly", "boils at once"}, {"whistles softly", "whistles loudly"}}
	sharedRows := func(want bool) func(support.Screen) bool {
		return func(s support.Screen) bool {
			for _, change := range changes {
				before, foundBefore := s.Find(change[0])
				after, foundAfter := s.Find(change[1])
				if !foundBefore || !foundAfter || (before.Y == after.Y) != want {
					return false
				}
			}
			return true
		}
	}
	focusDiff(terminal)
	terminal.Send("s")
	terminal.WaitFor("the old and new text of each changed line on one row at 200 columns", sharedRows(true))
	terminal.Resize(90, 40)
	terminal.WaitFor("the old and new text of each changed line on separate rows at 90 columns", sharedRows(false))
	terminal.Resize(200, 40)
	terminal.WaitFor("the old and new text on one row again, without a key, back at 200 columns", sharedRows(true))
}

func TestPanelsFollowSize(t *testing.T) {
	t.Parallel()
	w := support.NewWorld(t)
	w.Write("kettle.txt", "boils slowly\n")
	w.Write("teapot.txt", "leaves\n")
	w.Commit("base")
	w.Write("kettle.txt", "boils at once\n")
	w.Write("teapot.txt", "bags\n")
	terminal := attach(t, w, support.TerminalOptions{Columns: 100, Rows: 30})
	// The title of the diff names the first file, so only the second one shows that the list is there.
	list := func(s support.Screen) bool { return s.Contains("teapot.txt") }
	diff := func(s support.Screen) bool { return s.Contains("boils at once") }
	onlyList := func(s support.Screen) bool { return list(s) && !diff(s) }
	onlyDiff := func(s support.Screen) bool { return diff(s) && !list(s) }

	terminal.WaitFor("the list and the diff together at 100x30", func(s support.Screen) bool { return list(s) && diff(s) })
	for _, columns := range []int{99, 80} {
		size := strconv.Itoa(columns) + "x30"
		terminal.Resize(columns, 30)
		first := terminal.WaitFor("only the list or only the diff at "+size, func(s support.Screen) bool { return list(s) != diff(s) })
		shown, other := onlyList, onlyDiff
		if diff(first) {
			shown, other = onlyDiff, onlyList
		}
		terminal.Send(support.KeyTab)
		terminal.WaitFor("only the other panel after Tab at "+size, other)
		terminal.Send(support.KeyTab)
		terminal.WaitFor("only the first panel again after a second Tab at "+size, shown)
	}
	terminal.Resize(40, 10)
	terminal.WaitFor("the review at 40x10", func(s support.Screen) bool { return list(s) || diff(s) })
	needed := func(s support.Screen) bool {
		numbers := regexp.MustCompile(`\d+`).FindAllString(s.String(), -1)
		return slices.Contains(numbers, "40") && slices.Contains(numbers, "10") &&
			!s.Contains("kettle") && !s.Contains("teapot") && !diff(s)
	}
	terminal.Resize(39, 24)
	terminal.WaitFor("only the size it needs, 40 and 10, at 39x24", needed)
	terminal.Resize(80, 9)
	terminal.WaitFor("only the size it needs, 40 and 10, at 80x9", needed)
}

var changedFile = struct{ before, after, removed, added string }{
	before:  "package tea\n\nfunc brew() string {\n\treturn \"leaves\"\n}\n",
	after:   "package tea\n\nfunc brew() string {\n\treturn \"bags\"\n}\n",
	removed: "return \"leaves\"", added: "return \"bags\"",
}

func changedWorld(t *testing.T) *support.World {
	t.Helper()
	w := support.NewWorld(t)
	w.Write("brew.go", changedFile.before)
	w.Commit("base")
	w.Write("brew.go", changedFile.after)
	return w
}

func TestColoursMatchBackground(t *testing.T) {
	t.Parallel()
	w := changedWorld(t)
	binary := startReview(t, w)
	white := w.StartTerminal(support.TerminalOptions{Background: color.White}, binary, "attach")
	black := w.StartTerminal(support.TerminalOptions{Background: color.Black}, binary, "attach")
	darker := func(s support.Screen) bool {
		return everyCell(s, color.White, func(text, background float64) bool { return text < background })
	}
	lighter := func(s support.Screen) bool {
		return everyCell(s, color.Black, func(text, background float64) bool { return text > background })
	}
	white.WaitFor("added and removed text darker than its background on white", darker)
	black.WaitFor("added and removed text lighter than its background on black", lighter)
	white.WaitFor("an added line with other colours than on black", func(onWhite support.Screen) bool {
		onBlack := black.Screen()
		return darker(onWhite) && lighter(onBlack) && !slices.Equal(chosenColours(onWhite), chosenColours(onBlack))
	})
}

// everyCell reports whether holds is true for the relative luminance of the text and of the background
// in each visible character of the added and the removed line.
func everyCell(s support.Screen, terminal color.Color, holds func(text, background float64) bool) bool {
	ownText := color.Color(color.Black)
	if terminal == color.Black {
		ownText = color.White
	}
	for _, line := range []string{changedFile.added, changedFile.removed} {
		cells := cellsOf(s, line)
		if len(cells) == 0 {
			return false
		}
		for _, cell := range cells {
			text, background := cell.Foreground, cell.Background
			if text == nil {
				text = ownText
			}
			if background == nil {
				background = terminal
			}
			if cell.Reverse {
				text, background = background, text
			}
			if !holds(luminance(text), luminance(background)) {
				return false
			}
		}
	}
	return true
}

// luminance is the relative luminance of WCAG 2: https://www.w3.org/TR/WCAG22/#dfn-relative-luminance.
func luminance(c color.Color) float64 {
	linear := func(channel uint32) float64 {
		v := float64(channel) / 0xffff
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b, _ := c.RGBA()
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// chosenColours returns the text and background colours that rvw chose for the added line. The
// terminal's own colour is the zero value.
func chosenColours(s support.Screen) [][4]uint32 {
	var out [][4]uint32
	for _, cell := range cellsOf(s, changedFile.added) {
		for _, c := range []color.Color{cell.Foreground, cell.Background} {
			var chosen [4]uint32
			if c != nil {
				chosen[0], chosen[1], chosen[2], chosen[3] = c.RGBA()
			}
			out = append(out, chosen)
		}
	}
	return out
}

func cellsOf(s support.Screen, text string) []support.Cell {
	at, found := s.Find(text)
	if !found {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.Cells[at.Y][at.X:at.X+len(text)]), func(c support.Cell) bool {
		return strings.TrimSpace(c.Text) == ""
	})
}

func TestNoColourKeepsSignsAndCursor(t *testing.T) {
	t.Parallel()
	w := changedWorld(t)
	w.Env = append(w.Env, "NO_COLOR=1")
	terminal := attach(t, w, support.TerminalOptions{})
	screen := terminal.WaitFor("the added and the removed line", func(s support.Screen) bool {
		return s.Contains(changedFile.added) && s.Contains(changedFile.removed)
	})
	for text, sign := range map[string]string{changedFile.added: "+", changedFile.removed: "-"} {
		at, _ := screen.Find(text)
		before, _, _ := strings.Cut(screen.Rows()[at.Y], text)
		if !strings.HasSuffix(strings.TrimSpace(before), sign) {
			t.Errorf("no %s before %q:\n%s", sign, text, screen)
		}
	}

	focusDiff(terminal)
	var first int
	terminal.WaitFor("a cursor line in the diff with a text style that its neighbours lack", func(s support.Screen) bool {
		line, styled := cursorLine(s)
		first = line
		return styled
	})
	terminal.Send(support.KeyDown)
	terminal.WaitFor("that text style on the next line only, after Down", func(s support.Screen) bool {
		line, styled := cursorLine(s)
		return styled && line == first+1
	})
	if codes := colourCodes(terminal.Raw()); len(codes) > 0 {
		t.Errorf("rvw attach wrote %d colour codes with NO_COLOR set, the first is %q", len(codes), codes[0])
	}
}

// cursorLine returns the row with the sign of the focused cursor. styled is true when all text of the
// diff in that row has a text style that no text in the diff's rows above and below has.
func cursorLine(s support.Screen) (row int, styled bool) {
	at, found := s.Find("▸")
	if !found || at.Y == 0 || at.Y+1 >= len(s.Cells) {
		return at.Y, false
	}
	texts := func(row int) []support.Cell {
		return slices.DeleteFunc(slices.Clone(s.Cells[row][at.X+1:]), func(c support.Cell) bool {
			return strings.TrimSpace(c.Text) == ""
		})
	}
	line, neighbours := texts(at.Y), slices.Concat(texts(at.Y-1), texts(at.Y+1))
	for _, has := range []func(support.Cell) bool{
		func(c support.Cell) bool { return c.Bold },
		func(c support.Cell) bool { return c.Faint },
		func(c support.Cell) bool { return c.Italic },
		func(c support.Cell) bool { return c.Underline },
		func(c support.Cell) bool { return c.Reverse },
	} {
		lacks := func(c support.Cell) bool { return !has(c) }
		if len(line) > 0 && !slices.ContainsFunc(line, lacks) && !slices.ContainsFunc(neighbours, has) {
			return at.Y, true
		}
	}
	return at.Y, false
}

// colourCodes returns the SGR sequences in raw with a parameter from 30 to 49 or from 90 to 107.
func colourCodes(raw string) []string {
	var found []string
	for _, sequence := range regexp.MustCompile("\x1b\\[([0-9;:]*)m").FindAllStringSubmatch(raw, -1) {
		for parameter := range strings.SplitSeq(sequence[1], ";") {
			number, _, _ := strings.Cut(parameter, ":")
			code, err := strconv.Atoi(number)
			if err == nil && (30 <= code && code <= 49 || 90 <= code && code <= 107) {
				found = append(found, sequence[0])
				break
			}
		}
	}
	return found
}

func TestBottomRowFollowsFocusAndWidth(t *testing.T) {
	t.Parallel()
	terminal := attach(t, changedWorld(t), support.TerminalOptions{Columns: 120})
	terminal.WaitFor("a bottom row with the keys of the list", func(s support.Screen) bool {
		row := bottomRow(s)
		return strings.Contains(row, listHint) && !strings.Contains(row, diffHint)
	})
	terminal.Send(support.KeyTab)
	wide := hints(terminal.WaitFor("a bottom row with the keys of the diff", func(s support.Screen) bool {
		row := bottomRow(s)
		return strings.Contains(row, diffHint) && !strings.Contains(row, listHint)
	}))
	terminal.Resize(40, 40)
	terminal.WaitFor("the first whole hints of "+strconv.Quote(strings.Join(wide, "  "))+" and then \"? keys\" at 40 columns",
		func(s support.Screen) bool {
			narrow := hints(s)
			last := len(narrow) - 1
			return last > 0 && last <= len(wide) && narrow[last] == "? keys" && slices.Equal(narrow[:last], wide[:last])
		})
}

func bottomRow(s support.Screen) string {
	rows := s.Rows()
	return rows[len(rows)-1]
}

// hints splits the bottom row at the two spaces between hints.
func hints(s support.Screen) []string { return strings.Split(strings.TrimSpace(bottomRow(s)), "  ") }

func startReview(t *testing.T, w *support.World) (binary string) {
	t.Helper()
	binary = support.BuildCurrent(t)
	w.Start(binary, "uncommitted")
	return binary
}

func attach(t *testing.T, w *support.World, options support.TerminalOptions) *support.Terminal {
	t.Helper()
	return w.StartTerminal(options, startReview(t, w), "attach")
}

func focusDiff(terminal *support.Terminal) {
	terminal.WaitFor("the list with the focus", func(s support.Screen) bool { return strings.Contains(bottomRow(s), listHint) })
	terminal.Send(support.KeyTab)
	terminal.WaitFor("the diff with the focus", func(s support.Screen) bool { return strings.Contains(bottomRow(s), diffHint) })
}
