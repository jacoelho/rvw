package finish_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/tui/cells"
	"github.com/jacoelho/rvw/internal/tui/finish"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

func about(id string, author reviewapi.Author, target reviewapi.Target) reviewapi.Comment {
	return reviewapi.Comment{ID: id, Author: author, Body: "body of " + id, Target: target}
}

func list() []reviewapi.Comment {
	return []reviewapi.Comment{
		about("whole", reviewapi.Human, reviewapi.Target{Kind: reviewapi.TargetReview}),
		about("file", reviewapi.Agent, reviewapi.Target{Kind: reviewapi.TargetFile, Path: "a.go"}),
		about("line", reviewapi.Human, reviewapi.Target{Kind: reviewapi.TargetLine, Path: "a.go", Side: reviewapi.Old, Line: 17}),
		about("range", reviewapi.Agent, reviewapi.Target{Kind: reviewapi.TargetRange, Path: "b.go", Side: reviewapi.New, Start: 3, End: 9}),
	}
}

func view(m *finish.Model) string {
	return ansi.Strip(m.View(theme.New(cells.Meter{}, theme.Dark), finish.Parts{Summary: "SUMMARY", Note: "NOTE"}))
}

func TestListNamesAuthorAndPlace(t *testing.T) {
	t.Parallel()
	var m finish.Model
	m.Resize(70, 24)
	m.SetComments(list())
	got := view(&m)
	for _, want := range []string{"Comments  4", "You   the review", "Agent a.go ", "You   a.go:17 (old)", "Agent b.go:3-9 ", "body of range", "NOTE"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in\n%s", want, got)
		}
	}
}

func TestAgentOnlyKeepsTheCursorOnItsComment(t *testing.T) {
	t.Parallel()
	var m finish.Model
	m.Resize(70, 24)
	m.SetComments(list())
	m.End()
	m.ToggleAgentOnly()
	if c, _ := m.Comment(); c.ID != "range" || len(m.Shown()) != 2 {
		t.Errorf("the cursor is on %q among %d comments, want range among 2", c.ID, len(m.Shown()))
	}
	m.ToggleAgentOnly()
	if c, _ := m.Comment(); c.ID != "range" || len(m.Shown()) != 4 {
		t.Errorf("the cursor is on %q among %d comments, want range among 4", c.ID, len(m.Shown()))
	}
}

func TestCursorStaysInTheListWhenItShrinks(t *testing.T) {
	t.Parallel()
	var m finish.Model
	m.Resize(70, 24)
	m.SetComments(list())
	m.End()
	m.SetComments(list()[:2])
	if c, ok := m.Comment(); !ok || c.ID != "file" {
		t.Errorf("the cursor is on %q, %v; want the last comment", c.ID, ok)
	}
	m.SetComments(nil)
	if _, ok := m.Comment(); ok {
		t.Error("an empty list has a comment at the cursor")
	}
}

func TestCommentAtTheCursorIsShown(t *testing.T) {
	t.Parallel()
	for _, height := range []int{7, 15, 16, 20} {
		var m finish.Model
		m.SetComments(list())
		m.FocusComments()
		m.Resize(36, height)
		for range list() {
			c, _ := m.Comment()
			if got := view(&m); !strings.Contains(got, "▸") || !strings.Contains(got, c.Body) {
				t.Errorf("height %d: %q at the cursor is not shown\n%s", height, c.Body, got)
			}
			m.Move(1)
		}
	}
}

func TestNextGoesRoundEveryPart(t *testing.T) {
	t.Parallel()
	var m finish.Model
	m.Next()
	if m.Focus() != finish.Comments {
		t.Fatalf("after the summary comes part %d", m.Focus())
	}
	for _, want := range []finish.Button{finish.Discard, finish.Copy, finish.CopyAndSend, finish.Send} {
		if m.Next(); m.Focus() != finish.Buttons || m.Button() != want {
			t.Fatalf("part %d, button %d; want button %d", m.Focus(), m.Button(), want)
		}
	}
	if m.Next(); m.Focus() != finish.Summary {
		t.Errorf("after the last button comes part %d", m.Focus())
	}
}
