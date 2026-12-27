package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
)

func onFile(id string, file int, version int64, body string) reviewapi.Comment {
	return reviewapi.Comment{
		ID: id, File: &file, Author: reviewapi.Agent, Body: body, Version: version,
		Target: reviewapi.Target{Kind: reviewapi.TargetLine, Path: string(rune('a'+file)) + ".go", Side: reviewapi.New, Line: 1},
	}
}

// finished gives the message of a finished change to m.
func finished(m *root, show func() tea.Cmd) { m.Update(written{show: show}) }

func draftOf(m *root, d reviewapi.Draft) written {
	return written{show: func() tea.Cmd { return m.showDraft(1, d, nil) }}
}

func draftWith(m *root, draft uint64, comments ...reviewapi.Comment) written {
	return draftOf(m, reviewapi.Draft{Draft: draft, Comments: comments})
}

// reading returns a root with the cursor in the diff of the first file.
func reading(t *testing.T, paths ...string) *root {
	t.Helper()
	m := started(t, 120, 24, paths...)
	loadShown(m, diffOf("line"))
	press(m, tea.KeyTab)
	return m
}

// shownText returns the screen once the drawing on it is laid out.
func shownText(m *root) string {
	arrange(m)
	return ansi.Strip(m.frame())
}

// arrange answers the open request for a layout of the shown drawing.
func arrange(m *root) {
	charts := m.charts()
	if charts == nil || !m.drawingReads[m.view].waiting {
		return
	}
	charts.drawing.Resize(m.screen.surface(), 1, 1)
	m.resize()
	if cmds, ok := m.arrangeDrawing()().(tea.BatchMsg); ok {
		m.Update(cmds[0]())
	}
}

func send(m *root, keys ...tea.KeyPressMsg) {
	for _, k := range keys {
		m.Update(k)
	}
}

func save(m *root) { send(m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}) }

func TestFailedSaveKeepsTheText(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	m.Update(draftWith(m, 1, onFile("a", 0, 3, "first")))
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"refused":    {&reviewclient.RefusedError{Status: 422, Reason: "too long"}, "too long"},
		"superseded": {reviewclient.ErrSuperseded, "refreshed. Save"},
	} {
		press(m, ']', tea.KeyEnter, '!')
		save(m)
		finished(m, func() tea.Cmd { return m.commentSaved(1, reviewapi.Comment{}, c.err) })
		if got := shownText(m); !strings.Contains(got, "first!") || !strings.Contains(got, c.want) {
			t.Errorf("%s: after the failure the screen is\n%s", name, got)
		}
		press(m, tea.KeyEscape, 'y')
	}
}

func TestSaveOverAnotherClientsEditAsksAgain(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	m.Update(draftWith(m, 1, onFile("a", 0, 3, "first")))
	press(m, ']', tea.KeyEnter, '!')
	save(m)
	finished(m, func() tea.Cmd { return m.commentSaved(1, reviewapi.Comment{}, reviewclient.ErrStaleEdit) })
	m.Update(draftWith(m, 2, onFile("a", 0, 4, "theirs")))
	if got := shownText(m); !strings.Contains(got, "first!") || !strings.Contains(got, "changed elsewhere") {
		t.Fatalf("after the stale edit the screen is\n%s", got)
	}
	if m.editor.version != 4 {
		t.Errorf("the next save replaces version %d, want 4", m.editor.version)
	}
}

func TestSaveOfACommentDeletedElsewhereAddsIt(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	m.Update(draftWith(m, 1, onFile("a", 0, 3, "first")))
	press(m, ']', tea.KeyEnter, '!')
	save(m)
	finished(m, func() tea.Cmd { return m.commentSaved(1, reviewapi.Comment{}, reviewclient.ErrStaleEdit) })
	m.Update(draftWith(m, 2))
	if got := shownText(m); !strings.Contains(got, "first!") || !strings.Contains(got, "deleted elsewhere") {
		t.Fatalf("after the deletion the screen is\n%s", got)
	}
	if m.editor.version != 0 || m.editor.id == "a" {
		t.Errorf("the next save is for comment %q version %d, want a new comment", m.editor.id, m.editor.version)
	}
}

func TestOpenEditorSurvivesChangesFromElsewhere(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go")
	press(m, 'c', 'h', 'i')
	m.Update(draftWith(m, 5, onFile("a", 0, 1, "theirs")))
	if got := shownText(m); !strings.Contains(got, "hi") || !strings.Contains(got, "theirs") {
		t.Errorf("after another client's comment the screen is\n%s", got)
	}
	m.Update(review(2, "0.go", "a.go", "b.go"))
	loadShown(m, diffOf("line"))
	if got := shownText(m); m.shown != 1 || !strings.Contains(got, "hi") || !strings.Contains(got, "ctrl+s save") {
		t.Errorf("after a new snapshot the screen is\n%s", got)
	}
}

func TestCommentKeysReachOtherFiles(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go", "c.go")
	m.Update(draftWith(m, 1, onFile("a", 0, 1, "in a"), onFile("c1", 2, 1, "first in c"), onFile("c2", 2, 1, "last in c")))
	at := func() string {
		c, _ := m.diff.Comment()
		return c.ID
	}
	load := func() { loadShown(m, diffOf("line")) }
	press(m, ']', ']')
	load()
	if got := at(); m.shown != 2 || got != "c1" {
		t.Fatalf("the second ] went to %q in file %d, want c1 in file 2", got, m.shown)
	}
	press(m, '[')
	load()
	if got := at(); m.shown != 0 || got != "a" {
		t.Fatalf("[ went to %q in file %d, want a in file 0", got, m.shown)
	}
	press(m, '[')
	if got := shownText(m); at() != "a" || !strings.Contains(got, "No more comments in this review.") {
		t.Errorf("[ on the first comment gives\n%s", got)
	}
	press(m, ']', ']')
	load()
	if got := at(); got != "c2" && got != "c1" {
		t.Errorf("] after coming back went to %q", got)
	}
}

func TestStatusReadsAChangedDraftOnce(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	status := statusLoaded{status: reviewapi.Status{Generation: 1, Arrangement: m.arrangement, Draft: 4}}
	m.Update(status)
	if !m.draftAsked {
		t.Fatal("a changed draft is not read")
	}
	m.Update(draftWith(m, 4))
	m.Update(status)
	if m.draftAsked {
		t.Error("a draft that is shown is read again")
	}
}

func TestBlankCommentIsNotSent(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	press(m, 'c', ' ')
	save(m)
	if got := shownText(m); m.editor == nil || m.editor.saving || !strings.Contains(got, "Write some text first.") {
		t.Errorf("saving a blank comment gives\n%s", got)
	}
}

func TestPasteGoesToTheEditorOnly(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	m.Update(tea.PasteMsg{Content: "q"})
	press(m, 'c')
	m.Update(tea.PasteMsg{Content: "one\ntwo"})
	if got := m.editor.text.Text(); got != "one\ntwo" {
		t.Errorf("the pasted text is %q", got)
	}
}

func TestNewCommentAfterARefreshIsAboutTheFile(t *testing.T) {
	t.Parallel()
	m, asked := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	press(m, 'c', 'h', 'i')
	m.Update(review(2, "a.go", "b.go"))
	loadShown(m, diffOf("other code"))
	has(t, m, "after the refresh", "New comment  file", "about the file now")
	_, cmd := m.Update(ctrl('s'))
	cmd()
	if got := (*asked)[len(*asked)-1]; !strings.Contains(got, `{"target":{"file":0,"target":"file"},"body":"hi"}`) {
		t.Errorf("the save sent %s, want a comment about the file", got)
	}
}

func TestEditedCommentFollowsARefresh(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	m.Update(draftWith(m, 1, onFile("a", 0, 3, "first")))
	press(m, ']', tea.KeyEnter, '!')
	refreshed, moved := review(2, "a.go"), onFile("a", 0, 1, "first")
	moved.Target.Line = 7
	refreshed.session.Comments = []reviewapi.Comment{moved}
	m.Update(refreshed)
	loadShown(m, diffOf("line"))
	has(t, m, "after the refresh", "Edit comment  new 7", "first!")
}

func TestNewCommentSaysThatItsFileLeft(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	press(m, 'c', 'h', 'i')
	m.Update(review(2, "b.go"))
	loadShown(m, diffOf("other code"))
	has(t, m, "after the refresh", "hi", "no longer part of the change")
}

func TestEditedCommentStaysOverItsFileAfterARefresh(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go")
	m.Update(draftWith(m, 1, onFile("a", 0, 3, "first")))
	press(m, ']', tea.KeyEnter, '!')
	next, moved := review(2, "b.go", "renamed.go"), onFile("a", 1, 1, "first")
	moved.Target.Path = "renamed.go"
	next.session.Comments = []reviewapi.Comment{moved}
	m.Update(next)
	if m.wanted != 1 {
		t.Errorf("the editor of the comment on renamed.go is over file %d, want 1", m.wanted)
	}
}

func TestFileWhosePathCannotBeNamedOpensNoEditor(t *testing.T) {
	t.Parallel()
	for name, key := range map[string]rune{"line": 'c', "file": 'C'} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := reading(t, "a.go")
			m.session.Files[0].Commentable = false
			press(m, key)
			has(t, m, "after the key", "cannot be named in a comment")
			lacks(t, m, "after the key", "New comment")
		})
	}
}
