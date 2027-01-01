package tui

import (
	"net/http"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round/comparison"
	"github.com/jacoelho/rvw/internal/tui/diffview"
)

func has(t *testing.T, m *root, step string, want ...string) {
	t.Helper()
	for _, w := range want {
		if got := shownText(m); !strings.Contains(got, w) {
			t.Fatalf("%s: the screen lacks %q:\n%s", step, w, got)
		}
	}
}

func lacks(t *testing.T, m *root, step, unwanted string) {
	t.Helper()
	if got := shownText(m); strings.Contains(got, unwanted) {
		t.Fatalf("%s: the screen shows %q:\n%s", step, unwanted, got)
	}
}

// replyTo returns the message of a reply to the last request of a read.
func replyTo[T any](r *read, show func(T, error) tea.Cmd, v T, err error) replied {
	return replied{to: r, number: r.number, show: func() tea.Cmd { return show(v, err) }}
}

// runSlow gives the message that follows when the read that cmd starts takes long.
func runSlow(m *root, cmd tea.Cmd) {
	if cmds, ok := cmd().(tea.BatchMsg); ok {
		m.Update(cmds[1]())
	}
}

func loadShown(m *root, diff reviewapi.FileDiff) {
	m.Update(replyTo(&m.fileRead, m.showFile, diff, nil))
}

func TestViewedChangesOnlyAfterTheServerSaved(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go", "c.go")
	press(m, 'v')
	has(t, m, "before the reply", "0/3 viewed")
	finished(m, func() tea.Cmd {
		return m.viewedSaved(viewedMark{generation: 1, files: []int{0}, viewed: true, next: true}, testError("disk full"))
	})
	has(t, m, "after a failure", "0/3 viewed", "Not saved: disk full")
	finished(m, func() tea.Cmd {
		return m.viewedSaved(viewedMark{generation: 1, files: []int{0}, viewed: true, next: true}, nil)
	})
	has(t, m, "after the reply", "1/3 viewed")
	if m.wanted != 1 || m.focus != panelDiff {
		t.Errorf("after the reply file %d and panel %d have the human, want file 1 in the diff", m.wanted, m.focus)
	}
}

func TestViewedReplyDoesNotMoveAHumanWhoWentOn(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go", "b.go", "c.go")
	press(m, 'v', 'j', 'j')
	finished(m, func() tea.Cmd {
		return m.viewedSaved(viewedMark{generation: 1, files: []int{0}, viewed: true, next: true}, nil)
	})
	if m.wanted != 2 {
		t.Errorf("the late reply went to file %d, want to stay on 2", m.wanted)
	}
	finished(m, func() tea.Cmd {
		return m.viewedSaved(viewedMark{generation: 9, files: []int{2}, viewed: true, next: true}, nil)
	})
	has(t, m, "a reply for another snapshot", "1/3 viewed")
}

func roundReview() reviewLoaded {
	msg := review(1, "a.go", "b.go", "c.go", "d.go")
	msg.session.LastReviewAt = time.Now()
	msg.session.Files[0].Round = reviewapi.Round{State: comparison.Changed, ReviewedAt: msg.session.LastReviewAt}
	msg.session.Files[1].Round.State = comparison.Same
	msg.session.Files[2].Round = reviewapi.Round{State: comparison.Same, ReviewedWs: true}
	return msg
}

func TestLastRoundIsSummedUpAndMarked(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	m.Update(roundReview())
	has(t, m, "a second round", "1 changed since, 1 new, 1 reviewed unchanged.", "a.go")
	press(m, tea.KeyEscape)
	lacks(t, m, "after Esc", "Your last review")
	loadShown(m, diffOf("x"))
	has(t, m, "all changes of a changed file", "changed since previous view, all shown")
	next := func() {
		press(m, 'j')
		loadShown(m, diffOf("x"))
	}
	next()
	has(t, m, "an unchanged file", "reviewed, unchanged")
	next()
	has(t, m, "a file reviewed with whitespace hidden", "reviewed with whitespace hidden")
	finished(m, func() tea.Cmd { return m.whitespaceSaved(1, true, nil) })
	has(t, m, "whitespace hidden again", "reviewed, unchanged")
	next()
	has(t, m, "a new file", "new since review")
}

func TestFilesChangedSinceTheyWereViewedInThisReview(t *testing.T) {
	t.Parallel()
	changed := reviewapi.Round{State: comparison.Changed}
	msg := review(1, "a.go", "b.go")
	msg.session.Files[0].Round = changed
	m := started(t, 140, 24, "a.go")
	m.Update(msg)
	has(t, m, "one changed file", "1 file changed since you viewed it.")
	lacks(t, m, "with no earlier review", "Your last review")
	if got := m.scopeOf(0); got != reviewapi.ScopeSince {
		t.Errorf("a changed file is asked for with scope %q", got)
	}
	since := diffOf("x")
	since.Scope = reviewapi.ScopeSince
	loadShown(m, since)
	has(t, m, "the changed file", "since previous view, a: all")
	m.Update(statusLoaded{status: reviewapi.Status{Generation: 1, CountsDone: true, Counts: []reviewapi.FileCount{{I: 0, Added: 3, Deleted: 2}}}})
	has(t, m, "the counts of the shown changes", "+1 of +3 -2")
	finished(m, func() tea.Cmd { return m.viewedSaved(viewedMark{generation: 1, files: []int{0}, viewed: true}, nil) })
	lacks(t, m, "the changed file viewed again", "since you viewed it")
	has(t, m, "the changed file viewed again", "since previous view, a: all", "1/2 viewed")
	finished(m, func() tea.Cmd { return m.viewedSaved(viewedMark{generation: 1, files: []int{0}}, nil) })
	has(t, m, "the mark removed", "1 file changed since you viewed it.")
	press(m, tea.KeyEscape, 'j')
	loadShown(m, diffOf("x"))
	lacks(t, m, "a file never viewed", "new since review")

	msg.session.Files[1].Round = changed
	m = started(t, 140, 24, "a.go")
	m.Update(msg)
	has(t, m, "two changed files", "2 files changed since you viewed them.")

	msg = roundReview()
	msg.session.Files[1].Round = changed
	m = started(t, 140, 24, "a.go")
	m.Update(msg)
	has(t, m, "after an earlier review", "1 changed since, 1 changed since you viewed it in this review, 1 new")

	msg = review(1, "a.go", "b.go")
	msg.session.Files[0].Round.State = comparison.BaseChanged
	m = started(t, 140, 24, "a.go")
	m.Update(msg)
	loadShown(m, diffOf("x"))
	has(t, m, "only the base changed", "base changed")
}

func TestAClosedRoundNoticeComesBackAfterARefresh(t *testing.T) {
	t.Parallel()
	changed := reviewapi.Round{State: comparison.Changed}
	msg := review(1, "a.go", "b.go")
	msg.session.Files[0].Round = changed
	m := started(t, 140, 24, "a.go")
	m.Update(msg)
	press(m, tea.KeyEscape)
	lacks(t, m, "after Esc", "since you viewed")
	msg.session.Generation, msg.session.Files[1].Round = 2, changed
	m.Update(msg)
	has(t, m, "a refresh with another changed file", "2 files changed since you viewed them.")
}

func TestCountsSayWhenNoLineChangedSinceThePreviousView(t *testing.T) {
	t.Parallel()
	msg := review(1, "a.go")
	msg.session.Files[0].Round.State = comparison.Changed
	m := started(t, 140, 24, "a.go")
	m.Update(msg)
	loadShown(m, reviewapi.FileDiff{Kind: reviewapi.KindModeOnly, Scope: reviewapi.ScopeSince})
	m.Update(statusLoaded{status: reviewapi.Status{Generation: 1, CountsDone: true, Counts: []reviewapi.FileCount{{I: 0, Added: 40}}}})
	has(t, m, "a file whose mode alone changed", "0 of +40")
}

func TestScopeGoesBetweenSinceAndAll(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	m.Update(roundReview())
	since := diffOf("x")
	since.Scope = reviewapi.ScopeSince
	loadShown(m, since)
	if got := m.scopeOf(0); got != reviewapi.ScopeSince {
		t.Fatalf("a changed file is asked for with scope %q", got)
	}
	has(t, m, "the changes since the review", "since previous view, a: all")
	press(m, tea.KeyTab, 'a')
	if got := m.scopeOf(0); got != reviewapi.ScopeAll || !m.fileRead.waiting {
		t.Fatalf("after a: scope %q, asked again: %v", got, m.fileRead.waiting)
	}
	loadShown(m, diffOf("x"))
	press(m, 'a')
	if got := m.scopeOf(0); got != reviewapi.ScopeSince {
		t.Errorf("after the second a: scope %q", got)
	}
	if got := m.scopeOf(1); got != reviewapi.ScopeAll {
		t.Errorf("an unchanged file is asked for with scope %q", got)
	}
}

func TestOldLineOfAChangedFileShowsAllChanges(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	m.Update(roundReview())
	since := diffOf("x")
	since.Scope = reviewapi.ScopeSince
	loadShown(m, since)
	m.openAt(0, diffview.Lines{Start: 1, End: 1, Side: diffview.Old})
	if got := m.scopeOf(0); got != reviewapi.ScopeAll {
		t.Errorf("an old line is looked for with scope %q", got)
	}
}

func TestCommentOnOldCodeIsShownAtItsLine(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	m.Update(roundReview())
	since := diffOf("x")
	since.Scope = reviewapi.ScopeSince
	loadShown(m, since)
	old := onFile("o", 0, 1, "why gone")
	old.Target.Side = reviewapi.Old
	m.Update(draftWith(m, 1, old))
	press(m, tea.KeyTab, '[')
	if got := m.scopeOf(0); got != reviewapi.ScopeAll || !m.fileRead.waiting {
		t.Fatalf("[ on a comment about old code leaves scope %q, asked again: %v", got, m.fileRead.waiting)
	}
	all := diffOf("x")
	all.Hunks[0].Blocks[0].Changes[0].Old = &reviewapi.Line{Old: 1, Text: "gone"}
	all.Count.Deleted = 1
	loadShown(m, all)
	if c, _ := m.diff.Comment(); c.ID != "o" {
		t.Errorf("among all changes the cursor is on comment %q", c.ID)
	}
}

func TestNoticesComeOneAtATime(t *testing.T) {
	t.Parallel()
	const outdated, moved, renames = "have changed since this snapshot", "moved 1 comment:", "Only exact renames"
	m := started(t, 200, 24, "a.go")
	msg := review(2, "a.go")
	msg.session.RenameDetection = reviewapi.RenameDetectionLimitExceeded
	msg.session.Moved = []reviewapi.Moved{{
		From: reviewapi.Target{Kind: reviewapi.TargetLine, Path: "a.go", Side: reviewapi.New, Line: 4},
		To:   reviewapi.Target{Kind: reviewapi.TargetFile, Path: "a.go"},
	}}
	m.Update(msg)
	m.Update(statusLoaded{status: reviewapi.Status{Generation: 2, Changed: true}})
	has(t, m, "outdated", outdated, "r refresh")
	press(m, tea.KeyEscape)
	has(t, m, "Esc on a notice that stays", outdated)

	msg.session.Generation = 3
	m.Update(msg)
	has(t, m, "after the refresh", moved)
	press(m, 'm')
	has(t, m, "the moved comments", "a.go · line 4 (new) → a.go")
	press(m, tea.KeyEscape, tea.KeyEscape)
	has(t, m, "moved closed", renames)
	press(m, tea.KeyEscape)
	lacks(t, m, "all closed", renames)
	m.Update(statusLoaded{status: reviewapi.Status{Generation: 3}})
	lacks(t, m, "a status later", moved)
}

func TestRefreshSaysWhenNothingChanged(t *testing.T) {
	t.Parallel()
	m := reading(t, "a.go")
	press(m, 'r')
	has(t, m, "while refreshing", "Refreshing…")
	finished(m, func() tea.Cmd { return m.refreshed(reviewapi.Refresh{Generation: 1, Unchanged: true}, nil) })
	has(t, m, "the same change", "Nothing changed")
	if m.reloading {
		t.Error("an unchanged review is loaded again")
	}
	finished(m, func() tea.Cmd { return m.refreshed(reviewapi.Refresh{Generation: 2}, nil) })
	if !m.reloading {
		t.Error("a new snapshot is not loaded")
	}
}

func TestEarlierCommentIsCopiedOnce(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	msg := review(1, "a.go")
	file := 0
	msg.session.Earlier = []reviewapi.EarlierComment{{
		ID: "e1", File: &file, Author: reviewapi.Human, At: time.Now(), Body: "rename this", Status: reviewapi.EarlierUnplaced,
		Target: reviewapi.Target{Kind: reviewapi.TargetLine, Path: "a.go", Side: reviewapi.New, Line: 7},
	}}
	m.Update(msg)
	diff := diffOf("x")
	diff.Earlier = []reviewapi.EarlierPlacement{{ID: "e1", Status: reviewapi.EarlierCurrent, Side: reviewapi.New, Start: 1, End: 1}}
	loadShown(m, diff)
	press(m, tea.KeyTab, tea.KeyDown)
	has(t, m, "on the earlier comment", "rename this", "current  new 1", "enter still applies")
	press(m, tea.KeyEnter)
	copied := reviewapi.Comment{
		ID: "n1", File: &file, Author: reviewapi.Human, Body: "rename this", CopiedFrom: "e1", Version: 1,
		Target: reviewapi.Target{Kind: reviewapi.TargetLine, Path: "a.go", Side: reviewapi.New, Line: 1},
	}
	finished(m, func() tea.Cmd { return m.earlierCopied(1, copied, nil) })
	has(t, m, "after the copy", "Copied the comment", "current, copied", "1 comment")
	press(m, tea.KeyEnter)
	has(t, m, "a second copy", "in your review already")
}

func TestGroupPanelDescribesTheStep(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	msg := review(1, "a.go", "b.go")
	step := 0
	msg.session.Steps = []reviewapi.Step{{Title: "Store first", Note: "Read the store before its callers.", Files: []int{0, 1}}}
	msg.arrangement.Rows = append([]reviewapi.ArrangementRow{
		{Kind: reviewapi.ArrangementStep, Key: "s:0", Label: "Store first", Step: &step, Count: 2},
	}, msg.arrangement.Rows...)
	msg.arrangement.Rows[1].Depth, msg.arrangement.Rows[2].Depth = 1, 1
	m.Update(msg)
	press(m, tea.KeyUp)
	has(t, m, "on the heading", "Step 1 of 1  Store first", "Read the store before its callers.", "0/2 viewed", "v all viewed")
}

func TestViewedOnAHeadingIsForAllItsFiles(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	msg := review(1, "a.go", "b.go")
	msg.arrangement.Rows = append([]reviewapi.ArrangementRow{{Kind: reviewapi.ArrangementDir, Key: "d:x", Label: "x", Count: 2}}, msg.arrangement.Rows...)
	msg.arrangement.Rows[1].Depth, msg.arrangement.Rows[2].Depth = 1, 1
	msg.session.Viewed = []int{0}
	m.Update(msg)
	asked := serving(t, m, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	press(m, tea.KeyUp)
	for _, want := range []struct{ text, request string }{
		{"2/2 viewed", `PUT /api/viewed {"files":[0,1],"viewed":true}`},
		{"0/2 viewed", `PUT /api/viewed {"files":[0,1],"viewed":false}`},
	} {
		press(m, 'v')
		m.Update(m.writes.running())
		if got := (*asked)[len(*asked)-1]; got != want.request {
			t.Fatalf("v on the heading sends %s, want %s", got, want.request)
		}
		has(t, m, "after the reply", want.text)
	}
}

func TestEscGoesBackOneStepAtATime(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	m.Update(roundReview())
	press(m, '/', 'a')
	answerFilter(m, 0)
	press(m, tea.KeyEnter, tea.KeyTab, tea.KeyEscape)
	lacks(t, m, "the first Esc", "Your last review")
	if m.focus != panelDiff {
		t.Fatal("the first Esc closes the notice and leaves the diff")
	}
	press(m, tea.KeyEscape)
	if m.focus != panelList || m.filter == "" {
		t.Fatalf("the second Esc gives panel %d and filter %q", m.focus, m.filter)
	}
	press(m, tea.KeyEscape)
	if m.filter != "" {
		t.Errorf("the third Esc leaves the filter %q", m.filter)
	}
}

func TestEarlierCommentWithoutAFileIsReadOnFinish(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	msg := review(1, "a.go")
	msg.session.Earlier = []reviewapi.EarlierComment{{
		ID: "e", Author: reviewapi.Human, At: time.Now(), Body: "keep this file",
		Target: reviewapi.Target{Kind: reviewapi.TargetFile, Path: "gone.go"},
	}}
	m.Update(msg)
	send(m, ctrl('s'))
	press(m, tea.KeyTab)
	has(t, m, "the Finish screen", "gone.go", "keep this file", "Comments  0")
}

func TestChangeCheckWaitsForTheLineCounts(t *testing.T) {
	t.Parallel()
	m := started(t, 120, 24, "a.go")
	m.Update(statusLoaded{status: reviewapi.Status{Generation: 1, Next: 1}})
	if m.countsDone {
		t.Error("a status with counts still to come lets the change check start")
	}
	m.Update(statusLoaded{status: reviewapi.Status{Generation: 1, Next: 1, CountsDone: true}})
	if !m.countsDone {
		t.Error("a status with all counts does not let the change check start")
	}
}

func TestHumanIsToldOnceWhatTheServerCouldNotRead(t *testing.T) {
	t.Parallel()
	m := started(t, 140, 24, "a.go")
	failed := statusLoaded{status: reviewapi.Status{Generation: 1, CountsError: "x", WhitespaceError: "y"}}
	m.Update(failed)
	has(t, m, "the first status with a failed read", "line counts unavailable", "whitespace-only files not grouped")
	m.flash = ""
	m.Update(failed)
	if m.flash != "" {
		t.Errorf("the next status tells it again: %q", m.flash)
	}
}
