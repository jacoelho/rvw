package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"

	"github.com/charmbracelet/x/ansi"
)

func startedWithDiagrams(t *testing.T, width int) *root {
	t.Helper()
	m := newRoot(t.Context(), nil)
	m.Update(tea.WindowSizeMsg{Width: width, Height: 20})
	msg := review(1, "a.txt", "b.txt", "c.txt")
	msg.session.Diagrams = []reviewapi.Diagram{
		{Title: "Flow", Nodes: []reviewapi.Node{{Label: "One", Files: []int{1}}, {Label: "Two", Files: []int{2, 0}}, {Label: "None"}}},
		{Title: "Second", Nodes: []reviewapi.Node{{Label: "Only"}}},
	}
	m.Update(msg)
	return m
}

func TestReviewOpensOnItsFirstDiagram(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	if got := shownText(m); !strings.Contains(got, "1 Files (3) [2 Diagrams (2)]") || !strings.Contains(got, "Flow") {
		t.Errorf("the first screen is\n%s", got)
	}
}

func TestKeysMoveBetweenDiagramsAndFiles(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	for _, step := range []struct {
		want string
		key  rune
	}{
		{"diagram 2 of 2", 'd'},
		{"[1 Files (3)]", '1'},
		{"diagram 2 of 2", 'd'},
		{"diagram 1 of 2", 'D'},
		{"[1 Files (3)]", tea.KeyEscape},
		{"[2 Diagrams (2)]", '2'},
		{"[1 Files (3)]", 'j'},
	} {
		press(m, step.key)
		if got := shownText(m); !strings.Contains(got, step.want) {
			t.Fatalf("after %q the screen lacks %q:\n%s", step.key, step.want, got)
		}
	}
}

func TestEnterOnANodeOpensItsFile(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 80)
	press(m, tea.KeyEnter)
	if file, ok := m.tree.File(); !ok || file != 1 || m.view != viewFiles || m.focus != panelDiff {
		t.Errorf("Enter on the node of b.txt shows file %d, view %d, panel %d", file, m.view, m.focus)
	}
}

func TestEnterOnANodeWithFilesListsThemInShownOrder(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	press(m, tea.KeyDown, tea.KeyEnter)
	got := shownText(m)
	first, second := strings.Index(got, "▸ a.txt"), strings.Index(got, "  c.txt")
	if first < 0 || second < first || strings.Count(got, "▸") != 1 {
		t.Fatalf("the list of files is\n%s\nwant the only cursor on a.txt", got)
	}
	press(m, tea.KeyDown, tea.KeyEnter)
	if file, _ := m.tree.File(); file != 2 || m.view != viewFiles || m.dialog != dialogNone {
		t.Errorf("Enter on c.txt shows file %d, view %d, dialog %d", file, m.view, m.dialog)
	}
}

func TestEnterOnANodeWithoutFilesDoesNothing(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	press(m, tea.KeyEnd)
	before := shownText(m)
	press(m, tea.KeyEnter)
	if got := shownText(m); got != before || strings.Contains(got, "enter") {
		t.Errorf("Enter on a node without files gives\n%s", got)
	}
}

func TestRefreshWithoutDiagramsShowsTheFiles(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	m.Update(review(2, "a.txt"))
	if got := shownText(m); !strings.Contains(got, "[1 Files (1)]") || strings.Contains(got, "Diagrams") {
		t.Errorf("the screen after the diagrams went is\n%s", got)
	}
}

func TestSteppingPastTheLastDiagramKeepsItsDrawing(t *testing.T) {
	t.Parallel()
	m := startedWithDiagrams(t, 120)
	press(m, 'd', 'd', 'd', 'd')
	drawn := shownText(m)
	press(m, 'd')
	if got := ansi.Strip(m.frame()); m.drawingReads[viewDiagrams].waiting || got != drawn {
		t.Errorf("the drawing is laid out again:\n%s", got)
	}
}
