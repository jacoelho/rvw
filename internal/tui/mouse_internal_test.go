package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/finish"
)

// clickOn presses the left button on a text of the screen.
func clickOn(t *testing.T, m *root, text string) tea.Cmd {
	t.Helper()
	for y, line := range strings.Split(shownText(m), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			_, cmd := m.Update(tea.MouseClickMsg{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft})
			return cmd
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", text, shownText(m))
	return nil
}

func TestClickOnAFileShowsIt(t *testing.T) {
	t.Parallel()
	for width, want := range map[int]panel{120: panelList, 80: panelDiff} {
		m := started(t, width, 24, "a.txt", "b.txt")
		m.focus = panelList
		clickOn(t, m, "b.txt")
		if m.wanted != 1 || m.focus != want {
			t.Errorf("%d columns: a click on b.txt wants file %d with panel %d, want file 1 with panel %d", width, m.wanted, m.focus, want)
		}
	}
}

func TestClickOnAViewShowsIt(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	for text, want := range map[string]view{"1 Files": viewFiles, "2 Diagrams": viewDiagrams} {
		clickOn(t, m, text)
		if m.view != want {
			t.Errorf("a click on %q shows view %d", text, m.view)
		}
	}
}

func TestSecondClickOnANodeOpensItsFile(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	clickOn(t, m, "Two")
	if m.dialog != dialogNone {
		t.Error("the first click opens a file")
	}
	clickOn(t, m, "One")
	clickOn(t, m, "One")
	if m.view != viewFiles || m.wanted != 1 {
		t.Errorf("two clicks on a node show view %d, file %d; want its file 1", m.view, m.wanted)
	}
}

func TestDragOverNumbersOnly(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.txt")
	x := m.width - m.diffWidth()
	m.Update(tea.MouseClickMsg{X: x + 30, Y: panelTop + 1, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x + 30, Y: panelTop + 2, Button: tea.MouseLeft})
	if m.diff.Selecting() {
		t.Error("dragging over the text selects lines")
	}
	m.Update(tea.MouseClickMsg{X: x + 3, Y: panelTop + 1, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: x + 3, Y: panelTop + 1})
	m.Update(tea.MouseMotionMsg{X: x + 3, Y: panelTop})
	if m.diff.Selecting() {
		t.Error("moving the mouse after the button is up selects lines")
	}
	if at, ok := m.diff.Lines(); !ok || at != (diffview.Lines{Start: 1, End: 1}) {
		t.Errorf("the click chose %+v", at)
	}
}

func TestClickDoesNotLoseText(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.txt", "b.txt")
	press(m, []rune("Cwords")...)
	clickOn(t, m, "b.txt")
	if got := shownText(m); m.wanted != 0 || !strings.Contains(got, "words") {
		t.Errorf("a click with an open editor shows file %d:\n%s", m.wanted, got)
	}
}

func TestClickInFinish(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.txt")
	m.setComments([]reviewapi.Comment{onFile("one", 0, 1, "first"), onFile("two", 0, 1, "second")})
	send(m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	clickOn(t, m, "second")
	if c, _ := m.finish.view.Comment(); c.ID != "two" || m.finish.view.Focus() != finish.Comments {
		t.Errorf("a click on the second comment chose %q", c.ID)
	}
	clickOn(t, m, "Discard review")
	if m.dialog != dialogDiscard {
		t.Errorf("a click on Discard review opened dialog %d", m.dialog)
	}
}

func TestWheelScrollsThePanelUnderTheMouse(t *testing.T) {
	t.Parallel()
	var paths []string
	for c := 'a'; c <= 'z'; c++ {
		paths = append(paths, string(c)+".txt")
	}
	m := started(t, 120, 12, paths...)
	m.Update(tea.MouseWheelMsg{X: 5, Y: 6, Button: tea.MouseWheelDown})
	if got := shownText(m); strings.Contains(got, " c.txt") || !strings.Contains(got, " d.txt") || m.wanted != 0 {
		t.Errorf("one step of the wheel wants file %d and shows\n%s", m.wanted, got)
	}
	m.Update(tea.MouseWheelMsg{X: 60, Y: 6, Button: tea.MouseWheelUp})
	if got := shownText(m); strings.Contains(got, " c.txt") {
		t.Errorf("the wheel over the diff scrolled the list:\n%s", got)
	}
}

func TestClickOnAViewLeavesTheFilter(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	press(m, '1', '/', 'a')
	clickOn(t, m, "Diagrams")
	if m.view != viewDiagrams || m.mode() == modeFilter {
		t.Errorf("after the click the view is %d, mode %d", m.view, m.mode())
	}
}

func TestWheelUnderAQuestionKeepsTheFile(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go", "b.go")
	loadShown(m, diffOf("first"))
	press(m, 'q')
	m.Update(tea.MouseWheelMsg{X: 2, Y: 5, Button: tea.MouseWheelDown})
	press(m, 'n')
	if m.wanted != 0 || m.shown != 0 {
		t.Errorf("after the wheel over the question file %d is wanted and %d shown, want 0 and 0", m.wanted, m.shown)
	}
}

func TestClickOnAGroupDescriptionKeepsIt(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	msg := review(1, "a.go", "b.go")
	msg.arrangement.Rows = append([]reviewapi.ArrangementRow{{Kind: reviewapi.ArrangementDir, Key: "d:x", Label: "x", Count: 2}}, msg.arrangement.Rows...)
	msg.arrangement.Rows[1].Depth, msg.arrangement.Rows[2].Depth = 1, 1
	m.Update(msg)
	loadShown(m, diffOf("x"))
	press(m, tea.KeyUp)
	before := shownText(m)
	m.Update(tea.MouseClickMsg{X: 60, Y: panelTop + 1, Button: tea.MouseLeft})
	if after := shownText(m); after != before {
		t.Errorf("a click in the group description changed the screen:\n%s", after)
	}
}

func TestFullWidthDiffUsesTheFileListSpace(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.txt", "b.txt")
	loadShown(m, diffOf("first"))
	press(m, 'T')
	m.Update(tea.MouseClickMsg{X: 3, Y: panelTop + 1, Button: tea.MouseLeft})
	if got := shownText(m); m.focus != panelDiff || m.wanted != 0 || strings.Contains(got, "b.txt") {
		t.Fatalf("click in full-width diff changed focus or file:\n%s", got)
	}
	press(m, 's')
	if !m.diff.Split() {
		t.Fatal("split did not use the full width")
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := shownText(m); m.diff.Split() || !strings.Contains(got, "first") {
		t.Fatalf("narrow diff should be unified:\n%s", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	if !m.diff.Split() {
		t.Fatal("widening did not restore split")
	}
	press(m, 'T')
	if got := shownText(m); !strings.Contains(got, "b.txt") || m.focus != panelList {
		t.Fatalf("file list did not return:\n%s", got)
	}
}

func TestFocusingFileListRevealsIt(t *testing.T) {
	t.Parallel()
	for _, key := range []rune{tea.KeyTab, tea.KeyEscape, '/'} {
		m := reading(t, "a.txt", "b.txt")
		press(m, 'T', key)
		if got := shownText(m); m.focus != panelList || !strings.Contains(got, "b.txt") {
			t.Errorf("%q did not reveal the file list:\n%s", key, got)
		}
	}
}

func TestHiddenFileListLeavesDiagramNodesVisible(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	press(m, '1', 'T', '2')
	clickOn(t, m, "Two")
	if got := shownText(m); !strings.Contains(got, "Flow") {
		t.Fatalf("diagram lost its drawing:\n%s", got)
	}
	press(m, '1')
	if got := shownText(m); strings.Contains(got, "c.txt") {
		t.Fatalf("file list returned after changing views:\n%s", got)
	}
}

func TestToggleFileListOnNarrowScreen(t *testing.T) {
	t.Parallel()
	m := started(t, 80, 24, "a.txt", "b.txt")
	loadShown(m, diffOf("first"))
	press(m, 'T')
	if got := shownText(m); !strings.Contains(got, "first") || strings.Contains(got, "b.txt") {
		t.Fatalf("expected only the diff:\n%s", got)
	}
	press(m, 'T')
	if got := shownText(m); strings.Contains(got, "first") || !strings.Contains(got, "b.txt") {
		t.Fatalf("expected only the list:\n%s", got)
	}
}

func TestChoosingTheDiffOnANarrowScreenKeepsTheListForAWideOne(t *testing.T) {
	t.Parallel()
	m := started(t, 80, 24, "a.txt", "b.txt")
	loadShown(m, diffOf("first"))
	press(m, 'T')
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 24})
	if got := shownText(m); !strings.Contains(got, "b.txt") || !strings.Contains(got, "first") {
		t.Errorf("want the list beside the diff:\n%s", got)
	}
}

func TestPanelRoundTripKeepsTheCursorOnADeletedLine(t *testing.T) {
	t.Parallel()
	m := started(t, 160, 24, "a.txt")
	loadShown(m, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Header: "@@", Blocks: []reviewapi.Block{
		{Context: []reviewapi.Line{{Old: 1, New: 1, Text: "one"}}},
		{Changes: []reviewapi.ChangeRow{{Old: &reviewapi.Line{Old: 2, Text: "gone"}}}},
		{Context: []reviewapi.Line{{Old: 3, New: 2, Text: "two"}}},
	}}}})
	press(m, 's', tea.KeyTab)
	want := diffview.Lines{Start: 2, End: 2, Side: diffview.Old}
	m.diff.GoTo(want)
	press(m, tea.KeyEscape, tea.KeyTab)
	if got, _ := m.diff.Line(); got != want {
		t.Errorf("the cursor is at %v, want %v", got, want)
	}
}

func TestTabGoesRoundTheSidesThatHaveCode(t *testing.T) {
	t.Parallel()
	line := &reviewapi.Line{Old: 1, New: 1, Text: "text"}
	for name, c := range map[string]struct {
		change reviewapi.ChangeRow
		side   diffview.Side
	}{
		"deleted file": {reviewapi.ChangeRow{Old: line}, diffview.Old},
		"new file":     {reviewapi.ChangeRow{New: line}, diffview.New},
	} {
		m := started(t, 160, 24, "a.txt")
		loadShown(m, reviewapi.FileDiff{Kind: reviewapi.KindText, Hunks: []reviewapi.Hunk{{Header: "@@", Blocks: []reviewapi.Block{{Changes: []reviewapi.ChangeRow{c.change}}}}}})
		press(m, 's', tea.KeyTab)
		if m.focus != panelDiff || m.diff.Side() != c.side {
			t.Errorf("%s: tab from the list went to panel %d, side %d", name, m.focus, m.diff.Side())
		}
		if got := shownText(m); !strings.Contains(got, "tab list") {
			t.Errorf("%s: the keys do not say that tab goes to the list:\n%s", name, got)
		}
		press(m, tea.KeyTab)
		if m.focus != panelList {
			t.Errorf("%s: tab from the only side with code did not go to the list", name)
		}
	}
}
