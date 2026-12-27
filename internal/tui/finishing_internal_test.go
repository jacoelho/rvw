package tui

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/tui/finish"
)

// serving makes the requests of m reach serve, and returns the list of those requests.
func serving(t *testing.T, m *root, serve http.HandlerFunc) *[]string {
	t.Helper()
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		asked = append(asked, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		serve(w, r)
	}))
	t.Cleanup(server.Close)
	client, err := reviewclient.New(server.URL + "/#token=t")
	if err != nil {
		t.Fatal(err)
	}
	m.client, m.generation = client, client.At(1)
	return &asked
}

// finishingReview returns a root whose requests reach serve, and the list of those requests.
func finishingReview(t *testing.T, serve http.HandlerFunc) (*root, *[]string) {
	t.Helper()
	m := reading(t, "a.go", "b.go")
	asked := serving(t, m, serve)
	m.copyText = func(_ context.Context, text string) error {
		*asked = append(*asked, "copy "+text)
		return nil
	}
	m.Update(draftWith(m, 1, onFile("a", 0, 3, "first"), onFile("b", 1, 5, "second")))
	return m, asked
}

// deliver answers the requests of a review that finish ends with d.
func deliver(t *testing.T, d reviewapi.Delivery) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		var err error
		switch r.URL.Path {
		case "/api/finish":
			err = json.MarshalWrite(w, d)
		case "/api/result.md":
			_, err = io.WriteString(w, "# Review")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
		if err != nil {
			t.Error(err)
		}
	}
}

// settled runs cmd and what follows from it. It reports whether the program ends.
func settled(m *root, cmd tea.Cmd) bool {
	for cmd != nil {
		msg := cmd()
		if _, quits := msg.(tea.QuitMsg); quits {
			return true
		}
		cmd = m.update(msg)
		m.resize()
	}
	return false
}

func onButton(m *root, b finish.Button) {
	for m.finish.view.Focus() != finish.Buttons || m.finish.view.Button() != b {
		press(m, tea.KeyTab)
	}
}

func TestSendSavesTheSummaryFirst(t *testing.T) {
	t.Parallel()
	m, asked := finishingReview(t, deliver(t, reviewapi.Delivery{Delivered: true, Markdown: "# Review"}))
	save(m)
	press(m, 'o', 'k')
	if !settled(m, m.settle(goalSend)) {
		t.Errorf("the program goes on after the review was delivered:\n%s", shownText(m))
	}
	want := []string{`PUT /api/summary {"summary":"ok"}`, "POST /api/finish"}
	if !slices.Equal(*asked, want) || !errors.Is(m.failure, reviewclient.ErrEnded) {
		t.Errorf("requests %q, failure %v; want %q and the end of the review", *asked, m.failure, want)
	}
}

func TestSummaryIsSavedWhenFinishCloses(t *testing.T) {
	t.Parallel()
	refuse := true
	m, asked := finishingReview(t, func(w http.ResponseWriter, _ *http.Request) {
		if refuse {
			http.Error(w, "too long", http.StatusUnprocessableEntity)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	save(m)
	press(m, 'o', 'k')
	settled(m, m.settle(goalClose))
	if got := shownText(m); m.finish == nil || !strings.Contains(got, "The summary is not saved: too long") || !strings.Contains(got, "ok") {
		t.Fatalf("after the refusal the screen is\n%s", got)
	}
	refuse = false
	settled(m, m.settle(goalClose))
	if m.finish != nil {
		t.Fatal("Finish stays open after the summary was saved")
	}
	save(m)
	if got := m.finish.summary.Text(); got != "ok" {
		t.Errorf("Finish opens again with the summary %q, want ok", got)
	}
	press(m, tea.KeyEscape)
	if m.finish != nil || len(*asked) != 2 {
		t.Errorf("closing without a change left Finish open: %v, or sent requests: %q", m.finish != nil, *asked)
	}
}

func TestCopyAndSend(t *testing.T) {
	t.Parallel()
	refused := errors.New("no clipboard")
	for name, c := range map[string]struct {
		copyErr  error
		markdown string
		shown    string // when the program goes on
		want     []string
	}{
		"copied first":       {markdown: "# Review", want: []string{"GET /api/result.md", "copy # Review", "POST /api/finish"}},
		"changed since":      {markdown: "# New", want: []string{"GET /api/result.md", "copy # Review", "POST /api/finish", "copy # New"}},
		"not without a copy": {copyErr: refused, shown: "Not copied: no clipboard", want: []string{"GET /api/result.md"}},
	} {
		m, asked := finishingReview(t, deliver(t, reviewapi.Delivery{Delivered: true, Markdown: c.markdown}))
		if c.copyErr != nil {
			m.copyText = func(context.Context, string) error { return c.copyErr }
		}
		save(m)
		onButton(m, finish.CopyAndSend)
		ended := settled(m, m.pressButton())
		if !slices.Equal(*asked, c.want) || ended != (c.shown == "") || !ended && !strings.Contains(shownText(m), c.shown) {
			t.Errorf("%s: requests %q, want %q; ended %v; screen\n%s", name, *asked, c.want, ended, shownText(m))
		}
	}
}

func TestEndOfTheReviewWaitsForTheDelivery(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		done outcome
		want string
	}{
		"not delivered": {
			outcome{goal: goalSend, asked: true, delivery: reviewapi.Delivery{Error: "the review result was not delivered: pipe", Markdown: "# Review"}},
			"c copy review",
		},
		"no reply": {outcome{goal: goalSend, asked: true, failed: "Not sent", err: io.ErrUnexpectedEOF}, "before it said whether"},
	} {
		m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
		save(m)
		m.settle(goalSend)
		if cmd := m.update(holdEnded{reviewclient.ErrEnded}); cmd != nil {
			t.Errorf("%s: the program ends before the reply of the send", name)
		}
		if cmd := m.update(written{show: func() tea.Cmd { return m.finishDone(c.done) }}); cmd != nil {
			t.Errorf("%s: the program ends before the human read about it", name)
		}
		m.resize()
		if cmd := m.update(statusLoaded{err: reviewclient.ErrEnded}); cmd != nil {
			t.Errorf("%s: the program ends by itself", name)
		}
		if got := shownText(m); !strings.Contains(got, c.want) {
			t.Errorf("%s: the screen is\n%s", name, got)
		}
		if cmd := m.press(tea.KeyPressMsg{Code: 'q', Text: "q"}); cmd == nil {
			t.Errorf("%s: q does not end the program", name)
		}
	}
}

func TestUndeliveredReviewCanBeCopied(t *testing.T) {
	t.Parallel()
	m, asked := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	m.farewell("not delivered", "# Review")
	m.Update(m.press(tea.KeyPressMsg{Code: 'c', Text: "c"})())
	if got := shownText(m); !slices.Equal(*asked, []string{"copy # Review"}) || !strings.Contains(got, "Copied the review") {
		t.Errorf("c did %q, the screen is\n%s", *asked, got)
	}
}

func TestHeldCtrlSOpensFinishOnly(t *testing.T) {
	t.Parallel()
	m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	save(m)
	send(m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl, IsRepeat: true})
	if m.finish == nil || m.finish.busy {
		t.Error("a repeated ctrl+s sends the review")
	}
}

func TestKeysWaitForTheRequestOfFinish(t *testing.T) {
	t.Parallel()
	m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	save(m)
	press(m, 'a')
	save(m)
	queued := len(m.writes.queue)
	save(m)
	press(m, 'b')
	m.Update(tea.PasteMsg{Content: "c"})
	if got := m.finish.summary.Text(); got != "a" || len(m.writes.queue) != queued {
		t.Errorf("while the review is sent, keys changed the summary to %q or queued more: %d, was %d", got, len(m.writes.queue), queued)
	}
}

func TestDeleteAllShown(t *testing.T) {
	t.Parallel()
	status := http.StatusPreconditionFailed
	m, asked := finishingReview(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	mine := onFile("mine", 0, 1, "mine")
	mine.Author = reviewapi.Human
	m.Update(draftWith(m, 2, onFile("a", 0, 3, "first"), mine, onFile("b", 1, 5, "second")))
	save(m)
	press(m, tea.KeyTab, 'a', 'X')
	if got := shownText(m); !strings.Contains(got, "Delete 2 comments?") {
		t.Fatalf("X shows\n%s", got)
	}
	m.dialog = dialogNone
	cmd := m.deleteAll()
	m.Update(cmd())
	if got := shownText(m); !strings.Contains(got, "Nothing is deleted") || len(m.session.Comments) != 3 {
		t.Fatalf("after a stale delete %d comments are left and the screen is\n%s", len(m.session.Comments), got)
	}
	m.Update(draftWith(m, 3, onFile("a", 0, 4, "first"), mine, onFile("b", 1, 5, "second")))
	status = http.StatusNoContent
	m.askDeleteAll()
	m.dialog = dialogNone
	m.Update(m.deleteAll()())
	if len(m.session.Comments) != 1 || m.session.Comments[0].ID != "mine" {
		t.Errorf("left are %+v, want the human's comment", m.session.Comments)
	}
	want := `POST /api/comments/delete {"comments":[{"id":"a","version":4},{"id":"b","version":5}]}`
	if got := (*asked)[len(*asked)-1]; got != want {
		t.Errorf("the last request is %q, want %q", got, want)
	}
}

func TestEditInFinishStaysThere(t *testing.T) {
	t.Parallel()
	m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	save(m)
	press(m, tea.KeyTab, tea.KeyDown, tea.KeyEnter, '!')
	if got := shownText(m); !strings.Contains(got, "second!") || m.editor.path != "b.go" {
		t.Fatalf("enter on the second comment edits %q:\n%s", m.editor.path, got)
	}
	save(m)
	changed := onFile("b", 1, 6, "second!")
	changed.Order = [4]int64{1}
	finished(m, func() tea.Cmd { return m.commentSaved(1, changed, nil) })
	if c, _ := m.finish.view.Comment(); m.editor != nil || c.Body != "second!" {
		t.Errorf("after the save the cursor is on %q, the editor is open: %v", c.Body, m.editor != nil)
	}
	press(m, 'c', 'x')
	if !m.editor.review {
		t.Error("c in Finish does not comment on the review")
	}
}

func TestSummaryFromElsewhere(t *testing.T) {
	t.Parallel()
	m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	save(m)
	m.Update(draftOf(m, reviewapi.Draft{Draft: 5, Summary: "theirs"}))
	if got := m.finish.summary.Text(); got != "theirs" {
		t.Errorf("an untouched summary shows %q, want theirs", got)
	}
	press(m, '!')
	m.Update(draftOf(m, reviewapi.Draft{Draft: 5, Summary: "again"}))
	if got := m.finish.summary.Text(); got != "theirs!" {
		t.Errorf("a summary being written became %q", got)
	}
}

func TestFinishFillsTheTerminalAtEverySize(t *testing.T) {
	t.Parallel()
	m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	save(m)
	for range 6 {
		for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 10}, {Width: 59, Height: 18}, {Width: 60, Height: 19}, {Width: 200, Height: 60}} {
			m.Update(size)
			lines := strings.Split(m.frame(), "\n")
			if len(lines) != size.Height {
				t.Errorf("%dx%d: %d lines", size.Width, size.Height, len(lines))
			}
			for i, line := range lines {
				if got := m.theme.Meter.Width(ansi.Strip(line)); got != size.Width {
					t.Errorf("%dx%d: line %d is %d cells: %q", size.Width, size.Height, i, got, line)
				}
			}
			if text := shownText(m); !strings.Contains(text, "Send review") || !strings.Contains(text, "not viewed") {
				t.Errorf("%dx%d: the buttons or the note are missing\n%s", size.Width, size.Height, text)
			}
		}
		press(m, tea.KeyTab)
	}
}

func TestSummaryWithControlCharactersChangesOnlyWithAnEdit(t *testing.T) {
	t.Parallel()
	m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	m.Update(draftOf(m, reviewapi.Draft{Draft: 5, Summary: "a\x1b[31mb"}))
	save(m)
	m.View()
	has(t, m, "the opened summary", "cannot hold", "a[31mb")
	if m.unsaved() {
		t.Error("opening the summary counts as a change")
	}
	press(m, 'x')
	if !m.unsaved() {
		t.Error("an edit of the summary does not count as a change")
	}
}

func TestFinishListsEarlierCommentsAfterARefresh(t *testing.T) {
	t.Parallel()
	m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	send(m, ctrl('s'))
	next := review(2, "a.go")
	next.session.Earlier = []reviewapi.EarlierComment{{Body: "about a file that left", Target: reviewapi.Target{Path: "b.go", Kind: reviewapi.TargetFile}}}
	m.Update(next)
	has(t, m, "after the refresh", "about a file that left")
}

func TestTabMovesTheFocusWhileTheReviewIsCopied(t *testing.T) {
	t.Parallel()
	m, _ := finishingReview(t, deliver(t, reviewapi.Delivery{}))
	save(m)
	m.settle(goalCopy)
	before := m.mode()
	press(m, tea.KeyTab)
	if m.mode() == before {
		t.Error("tab is lost while the review is copied")
	}
	if got := shownText(m); !strings.Contains(got, "Copying…") {
		t.Errorf("after tab the screen no longer says that the review is copied:\n%s", got)
	}
}
