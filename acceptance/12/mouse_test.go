//go:build darwin

// Package mouse_test checks the mouse in the terminal UI: clicking a file, scrolling the diff with the wheel,
// and dragging across line numbers to comment on a range.
package mouse_test

import (
	"fmt"
	"image"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	buttonLeft = 0
	dragLeft   = 32
	wheelDown  = 65

	pressed  = 'M'
	released = 'm'
)

func TestMouseSelectsAFileScrollsAndCommentsOnARange(t *testing.T) {
	t.Parallel()
	const first, last = 40, 44
	w := support.NewWorld(t)
	w.Write("cup.txt", "porcelain\n")
	w.Write("jug.txt", "tin\n")
	w.Write("tea.txt", leaves(3, 6))
	w.Commit("base")
	w.Write("cup.txt", "porcelain\nglass\n")
	w.Write("jug.txt", "tin\nenamel\n")
	w.Write("tea.txt", leaves(1, 72))
	binary := support.BuildCurrent(t)
	p := w.Start(binary, "uncommitted")
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")

	screen := terminal.WaitFor("the diff of the first file", func(s support.Screen) bool { return s.Contains("glass") && s.Contains("tea.txt") })
	waitMouseReports(terminal)
	name, _ := screen.Find("tea.txt")
	mouse(terminal, buttonLeft, name, pressed)
	mouse(terminal, buttonLeft, name, released)
	screen = terminal.WaitFor("the diff of tea.txt after a click on its name", func(s support.Screen) bool {
		return s.Contains(leaf(1)) && !s.Contains("glass") && painted(s)
	})

	const limit = 40
	for range limit {
		if screen.Contains(leaf(first)) && screen.Contains(leaf(last)) {
			break
		}
		before := firstLine(screen)
		over, _ := screen.Find(leaf(before))
		mouse(terminal, wheelDown, over, pressed)
		screen = terminal.WaitFor(fmt.Sprintf("a first line after %d when the wheel turns over the diff", before), func(s support.Screen) bool {
			return firstLine(s) > before && painted(s)
		})
	}

	var numbers []image.Point
	for line := last; line >= first; line-- {
		numbers = append(numbers, lineNumber(t, screen, line))
	}
	mouse(terminal, buttonLeft, numbers[0], pressed)
	for _, number := range numbers[1:] {
		mouse(terminal, dragLeft, number, pressed)
	}
	mouse(terminal, buttonLeft, numbers[len(numbers)-1], released)
	terminal.Send("c")
	terminal.WaitFor("an editor after c", func(s support.Screen) bool {
		rows := s.Rows()
		return strings.Contains(rows[len(rows)-1], "ctrl+s save")
	})
	terminal.Send("Which harvest?" + support.KeyCtrlS)

	comments := p.WaitComments(t, "a comment", func(c []support.Comment) bool { return len(c) > 0 })
	for i := range comments {
		comments[i].ID = ""
	}
	want := []support.Comment{{
		Author: "human", Body: "Which harvest?",
		Target: support.Target{Kind: "range", Path: "tea.txt", Side: "new", Start: first, End: last},
	}}
	if !slices.Equal(comments, want) {
		t.Errorf("comments in GET /api/session:\n%+v\nwant:\n%+v", comments, want)
	}
}

func leaf(line int) string { return fmt.Sprintf("leaf %02d", line) }

// leaves is a text of numbered lines.
func leaves(first, last int) string {
	var text strings.Builder
	for line := first; line <= last; line++ {
		text.WriteString(leaf(line) + "\n")
	}
	return text.String()
}

var leafText = regexp.MustCompile(`leaf \d\d`)

// firstLine is the number of the first line of tea.txt on the screen, 0 when there is none.
func firstLine(s support.Screen) int {
	for line := range 100 {
		if leafText.FindString(s.String()) == leaf(line) {
			return line
		}
	}
	return 0
}

// painted reports whether the lines on the screen follow each other. While the program paints a new
// position from the top, the rows below still show the old one.
func painted(s support.Screen) bool {
	first := firstLine(s)
	for i, shown := range leafText.FindAllString(s.String(), -1) {
		if shown != leaf(first+i) {
			return false
		}
	}
	return true
}

// lineNumber returns the last digit of the number before a line, which is its number on the new side.
func lineNumber(t *testing.T, s support.Screen, line int) image.Point {
	t.Helper()
	text, found := s.Find(leaf(line))
	if !found {
		t.Fatalf("the screen does not show line %d:\n%s", line, s)
	}
	number := strconv.Itoa(line)
	for x := text.X - len(number); x >= 0; x-- {
		shown := ""
		for _, cell := range s.Cells[text.Y][x : x+len(number)] {
			shown += cell.Text
		}
		if shown == number {
			return image.Pt(x+len(number)-1, text.Y)
		}
	}
	t.Fatalf("no line number %d stands before %q:\n%s", line, leaf(line), s)
	return image.Point{}
}

var modesSet = regexp.MustCompile(`\x1b\[\?([\d;]+)h`)

// waitMouseReports waits until the program has asked the terminal to report clicks and drags in SGR form.
// Without that a terminal sends nothing for the mouse.
func waitMouseReports(terminal *support.Terminal) {
	terminal.WaitFor("a request for mouse reports, which sets the modes 1006 and 1002 or 1003,", func(support.Screen) bool {
		var set []string
		for _, match := range modesSet.FindAllStringSubmatch(terminal.Raw(), -1) {
			set = append(set, strings.Split(match[1], ";")...)
		}
		return slices.Contains(set, "1006") && (slices.Contains(set, "1002") || slices.Contains(set, "1003"))
	})
}

// mouse sends the SGR report of a button at a cell, with pressed or released as its last character.
func mouse(terminal *support.Terminal, button int, at image.Point, action rune) {
	terminal.Send(fmt.Sprintf("\x1b[<%d;%d;%d%c", button, at.X+1, at.Y+1, action))
}
