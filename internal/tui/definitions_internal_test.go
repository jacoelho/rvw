package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diffview"
)

func numbered(n int) []reviewapi.Line {
	lines := make([]reviewapi.Line, n)
	for i := range lines {
		lines[i] = reviewapi.Line{New: i + 1, Text: fmt.Sprintf("code %d", i+1)}
	}
	return lines
}

func shape() reviewapi.Definition {
	return reviewapi.Definition{
		Name: "Shape", About: "type Shape interface",
		Definitions:     []reviewapi.Place{{Path: "lib/shape.go", Line: 60}},
		Implementations: []reviewapi.Place{{Path: "lib/shape.go", Line: 90}, {Path: "b.go", Line: 1}},
	}
}

func asked(t *testing.T, names ...reviewapi.Definition) *root {
	t.Helper()
	m := started(t, 120, 24, "a.go", "b.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, 'g')
	has(t, m, "while the server works", "Asking the language server")
	m.Update(replyTo(&m.definitionsRead, m.showDefinitions, reviewapi.Definitions{Names: names}, nil))
	return m
}

func answerCode(m *root, lines int) {
	m.Update(replyTo(&m.definitionsRead, m.showCode, reviewapi.ContextLines{Lines: numbered(lines)}, nil))
}

func TestOneNameShowsItsCodeAtOnce(t *testing.T) {
	t.Parallel()
	m := asked(t, shape())
	answerCode(m, 100)
	has(t, m, "the definition", "Shape  Definition  lib/shape.go:60  unchanged file", "▸ 60  code 60", " 61  code 61")
	if text := shownText(m); strings.Contains(text, "open in diff") || strings.Contains(text, "n p place") {
		t.Errorf("one place in an unchanged file offers keys that do nothing:\n%s", text)
	}
	press(m, tea.KeyEnter)
	has(t, m, "after Enter on a file outside the change", "lib/shape.go:60")
	press(m, tea.KeyTab)
	has(t, m, "the implementations", "Implements / implemented by  1 of 2", "▸ 90  code 90")
	press(m, 'n')
	answerCode(m, 5)
	has(t, m, "the next place", "2 of 2  b.go:1 ", "▸1  code 1", "n p place  enter open in diff")
	press(m, 'n')
	has(t, m, "after the last place", "2 of 2")
	press(m, tea.KeyEnter)
	if m.wanted != 1 || m.dialog != dialogNone || m.seek.at != (diffview.Lines{Start: 1, End: 1}) {
		t.Errorf("Enter shows file %d at %v with dialog %d, want line 1 of b.go", m.wanted, m.seek.at, m.dialog)
	}
}

func TestSeveralNamesAreListedFirst(t *testing.T) {
	t.Parallel()
	outside := reviewapi.Definition{Name: "Println", About: "func fmt.Println(a ...any)\n\nPrintln formats.", NoImplementations: "Println is a function"}
	m := asked(t, shape(), outside)
	before, _ := m.diff.Line()
	has(t, m, "the list", "Names on the line  2", "▸ Shape    type Shape interface", "Println  func fmt.Println(a ...any) Println formats.")
	press(m, tea.KeyDown, tea.KeyEnter)
	has(t, m, "a name from outside", "Println  Definition", "No definition in the reviewed files.", "func fmt.Println(a ...any)", "Println formats.")
	press(m, tea.KeyTab)
	has(t, m, "its implementations", "No implementations: Println is a function")
	press(m, tea.KeyEscape)
	if at, _ := m.diff.Line(); m.dialog != dialogNone || at != before || m.shown != 0 {
		t.Errorf("Escape leaves dialog %d on line %v, want the diff on %v", m.dialog, at, before)
	}
}

func TestClosedDefinitionsIgnoreALateReply(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, 'g')
	late := replyTo(&m.definitionsRead, m.showDefinitions, reviewapi.Definitions{Names: []reviewapi.Definition{shape()}}, nil)
	press(m, tea.KeyEscape)
	m.Update(late)
	if m.dialog != dialogNone || m.definitionsRead.waiting {
		t.Errorf("a late reply opened dialog %d", m.dialog)
	}
}

func TestDefinitionsSayWhyThereAreNone(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, 'g')
	m.Update(replyTo(&m.definitionsRead, m.showDefinitions, reviewapi.Definitions{Unavailable: "They need gopls."}, nil))
	has(t, m, "without a server", "They need gopls.")
	press(m, tea.KeyEnter, tea.KeyEscape, tea.KeyEnd, 'g')
	has(t, m, "on no line of code", "Put the cursor on a line of code")

	m = started(t, 120, 24, "a.go")
	since := diffOf("x")
	since.Scope = reviewapi.ScopeSince
	since.Hunks[0].Blocks[0].Changes[0].Old = &reviewapi.Line{Old: 1, Text: "old"}
	since.Count.Deleted = 1
	loadShown(m, since)
	press(m, tea.KeyTab, 'g')
	has(t, m, "on a line of the previous version", "Show all changes with a first")
}

func TestCodeWindowFitsAndScrollsWithinTheFile(t *testing.T) {
	t.Parallel()
	for width := minWidth; width < 140; width += 7 {
		m := asked(t, shape())
		m.Update(tea.WindowSizeMsg{Width: width, Height: minHeight})
		answerCode(m, 100)
		press(m, tea.KeyEnd)
		has(t, m, "the end", "100  code 100")
		press(m, tea.KeyHome, tea.KeyUp)
		has(t, m, "the start", "  1  code 1")
		for i, l := range strings.Split(shownText(m), "\n") {
			if n := len([]rune(l)); n != width {
				t.Fatalf("at %d cells row %d has %d: %q", width, i, n, l)
			}
		}
	}
}

func TestQuitQuestionStaysOverLateDefinitions(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, 'g')
	late := replyTo(&m.definitionsRead, m.showDefinitions, reviewapi.Definitions{Names: []reviewapi.Definition{shape()}}, nil)
	m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m.Update(late)
	if m.dialog != dialogQuit {
		t.Errorf("dialog %d replaced the question", m.dialog)
	}
}

func TestAnotherFileClosesTheDefinitions(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab)
	m.loadFile(1)
	press(m, 'g')
	loadShown(m, gapDiff())
	if m.shown != 1 || m.dialog != dialogNone {
		t.Errorf("file %d shows under dialog %d", m.shown, m.dialog)
	}
}

func TestImplementationsFitNarrowScreens(t *testing.T) {
	t.Parallel()
	long := shape()
	long.Name = strings.Repeat("TestLong", 20)
	for _, name := range []reviewapi.Definition{shape(), long} {
		m := asked(t, name)
		m.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
		answerCode(m, 100)
		press(m, tea.KeyTab)
		for i, l := range strings.Split(shownText(m), "\n") {
			if n := len([]rune(l)); n != minWidth {
				t.Fatalf("row %d has %d cells: %q", i, n, l)
			}
		}
	}
}

func TestImplementationsOfAPartlyLoadedProjectMayBeIncomplete(t *testing.T) {
	t.Parallel()
	alone := shape()
	alone.Implementations = nil
	for _, tc := range []struct {
		want string
		name reviewapi.Definition
	}{{"may be incomplete", shape()}, {"no Cargo.lock", alone}} {
		m := started(t, 120, 24, "a.go")
		loadShown(m, gapDiff())
		press(m, tea.KeyTab, 'g')
		m.Update(replyTo(&m.definitionsRead, m.showDefinitions, reviewapi.Definitions{Names: []reviewapi.Definition{tc.name}, Problem: "no Cargo.lock"}, nil))
		answerCode(m, 100)
		press(m, tea.KeyTab)
		has(t, m, "the implementations", tc.want)
	}
}

func TestNoDefinitionInAPartlyLoadedProjectGivesTheProblem(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	loadShown(m, gapDiff())
	press(m, tea.KeyTab, 'g')
	name := reviewapi.Definition{Name: "Shape", About: "type Shape"}
	m.Update(replyTo(&m.definitionsRead, m.showDefinitions, reviewapi.Definitions{Names: []reviewapi.Definition{name}, Problem: "no Cargo.lock"}, nil))
	has(t, m, "the definition", "No definition in the reviewed files", "no Cargo.lock", "type Shape")
}
