//go:build darwin

// Package finish_test checks what the Finish screen of the terminal UI does to the review: it sends it,
// copies it and discards it.
package finish_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	commentBody  = "Say for how long.\nThe café asks for 3 minutes – exactly."
	firstLine    = "The order is right."
	secondLine   = "One time is missing."
	typedSummary = firstLine + support.KeyEnter + secondLine
	savedSummary = firstLine + "\n" + secondLine
)

var buttons = []string{"Discard review", "Copy", "Copy and send", "Send review"}

func TestSendPrintsReviewAndEndsBothPrograms(t *testing.T) {
	t.Parallel()
	w := changedWorld(t)
	binary := support.BuildCurrent(t)
	p := w.Start(binary, "uncommitted")
	saveComment(t, p)
	mustDo(t, p, support.Request{Method: http.MethodPut, Path: "/api/viewed", Body: `{"files":[2],"viewed":true}`})
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")

	openFinish(terminal)
	terminal.WaitFor("the number of files not viewed", showsAll("2 of 3 files not viewed"))
	typeSummary(terminal)
	terminal.Send(support.KeyCtrlS)

	if code := terminal.WaitExit(); code != 0 {
		t.Errorf("rvw attach exited %d after the review was sent, want 0", code)
	}
	if code := p.WaitExit(); code != 0 {
		t.Errorf("the starter exited %d after the review was sent, want 0; stderr:\n%s", code, p.Stderr())
	}
	base := w.Git("rev-parse", "HEAD^{tree}")
	w.Git("add", "-A")
	head := w.Git("write-tree")
	want := fmt.Sprintf("# Review\n\nSource: uncommitted changes (base %s, head %s)\n\n"+
		"## Summary\n\n> The order is right.\n> One time is missing.\n\n"+
		"## Comments\n\n### `kettle.txt`:2 (new)\n\n```\nboils at once\n```\n\n"+
		"(human)\n> Say for how long.\n> The café asks for 3 minutes – exactly.\n", base[:7], head[:7])
	if got := p.Stdout(); got != want {
		t.Errorf("stdout of the starter:\n%s\nwant one review:\n%s", got, want)
	}
}

func TestUndeliveredReviewKeepsTerminalOpen(t *testing.T) {
	t.Parallel()
	const stays = 5 * time.Second
	w := changedWorld(t)
	binary := support.BuildCurrent(t)
	p, stdout := w.StartWithPipe(binary, "uncommitted")
	saveComment(t, p)
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")
	openFinish(terminal)
	typeSummary(terminal)
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}

	terminal.Send(support.KeyCtrlS)
	sent := time.Now()
	saysUndelivered := func(s support.Screen) bool { return strings.Contains(strings.ToLower(s.String()), "not delivered") }
	terminal.WaitFor("that the review was not delivered", saysUndelivered)
	if code := p.WaitExit(); code != 1 {
		t.Errorf("the starter exited %d after a failed delivery, want 1; stderr:\n%s", code, p.Stderr())
	}
	time.Sleep(time.Until(sent.Add(stays)))
	if !terminal.Running() {
		t.Errorf("rvw attach ended within %v of a failed delivery", stays)
	}
	if screen := terminal.Screen(); !saysUndelivered(screen) {
		t.Errorf("%v after a failed delivery the terminal does not say that the review was not delivered:\n%s", stays, screen)
	}

	next := w.Start(binary, "uncommitted")
	if got := bodies(next.Comments(t)); !slices.Equal(got, []string{commentBody}) {
		t.Errorf("comments of the next run = %q, want the draft's %q", got, commentBody)
	}
	if got := summary(t, next); got != savedSummary {
		t.Errorf("summary of the next run = %q, want the draft's %q", got, savedSummary)
	}
}

func TestCopyKeepsReviewAndDiscardEndsIt(t *testing.T) {
	t.Parallel()
	w := changedWorld(t)
	clipboard := filepath.Join(w.Root, "clipboard")
	w.FakeProgram("pbcopy", "#!/bin/sh\ncat >'"+clipboard+".part' && mv '"+clipboard+".part' '"+clipboard+"'\n")
	binary := support.BuildCurrent(t)
	p := w.Start(binary, "uncommitted")
	saveComment(t, p)
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")
	openFinish(terminal)
	typeSummary(terminal)

	pressButton(t, terminal, "Copy")
	copied := waitFile(t, clipboard)
	want := mustDo(t, p, support.Request{Method: http.MethodGet, Path: "/api/result.md"}).Body
	if copied != want {
		t.Errorf("pbcopy got:\n%s\nwant the bytes of GET /api/result.md:\n%s", copied, want)
	}
	if !strings.Contains(copied, firstLine) {
		t.Errorf("pbcopy got a review without the typed summary:\n%s", copied)
	}
	if !terminal.Running() || !p.Running() {
		t.Errorf("after Copy: rvw attach runs: %v, the starter runs: %v; want both", terminal.Running(), p.Running())
	}

	pressButton(t, terminal, "Discard review")
	terminal.WaitFor("a question after Discard review", asking)
	terminal.Send("y")
	if code := p.WaitExit(); code != 3 {
		t.Errorf("the starter exited %d after the review was discarded, want 3; stderr:\n%s", code, p.Stderr())
	}
	if got := p.Stdout(); got != "" {
		t.Errorf("stdout after the review was discarded = %q, want none", got)
	}
	next := w.Start(binary, "uncommitted")
	if got := bodies(next.Comments(t)); len(got) != 0 {
		t.Errorf("comments of the next run = %q, want none", got)
	}
}

func changedWorld(t *testing.T) *support.World {
	t.Helper()
	w := support.NewWorld(t)
	w.Write("kettle.txt", "water\nboils slowly\nsteam\n")
	w.Write("saucer.txt", "porcelain\n")
	w.Write("teapot.txt", "leaves\n")
	w.Commit("base")
	w.Write("kettle.txt", "water\nboils at once\nsteam\n")
	w.Write("saucer.txt", "glass\n")
	w.Write("teapot.txt", "leaves\nmore leaves\n")
	return w
}

func mustDo(t *testing.T, p *support.Process, request support.Request) support.Reply {
	t.Helper()
	reply := p.Do(request)
	if reply.Status >= http.StatusBadRequest {
		t.Fatalf("%s %s: status %d: %s", request.Method, request.Path, reply.Status, reply.Body)
	}
	return reply
}

func saveComment(t *testing.T, p *support.Process) {
	t.Helper()
	mustDo(t, p, support.Request{
		Method: http.MethodPut, Path: "/api/comments/time", Header: http.Header{"If-None-Match": {"*"}},
		Body: fmt.Sprintf(`{"target":{"target":"line","file":0,"side":"new","line":2},"body":%q}`, commentBody),
	})
}

func bodies(comments []support.Comment) []string {
	out := make([]string, len(comments))
	for i, c := range comments {
		out[i] = c.Body
	}
	return out
}

func summary(t *testing.T, p *support.Process) string {
	t.Helper()
	var session struct {
		Summary string `json:"summary"`
	}
	reply := mustDo(t, p, support.Request{Method: http.MethodGet, Path: "/api/session"})
	if err := json.Unmarshal([]byte(reply.Body), &session); err != nil {
		t.Fatalf("GET /api/session: %v: %s", err, reply.Body)
	}
	return session.Summary
}

func waitFile(t *testing.T, path string) string {
	t.Helper()
	const limit = 30 * time.Second
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		data, err := os.ReadFile(path)
		if err == nil {
			return string(data)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	t.Fatalf("no program wrote %s within %v", path, limit)
	return ""
}

func showsAll(texts ...string) func(support.Screen) bool {
	return func(s support.Screen) bool {
		return !slices.ContainsFunc(texts, func(text string) bool { return !s.Contains(text) })
	}
}

func openFinish(terminal *support.Terminal) {
	terminal.WaitFor("the review", showsAll("kettle.txt", "saucer.txt", "teapot.txt", "boils at once"))
	terminal.Send(support.KeyCtrlS)
	terminal.WaitFor("the Finish screen", showsAll("Finish review", "Summary (optional)"))
}

func typeSummary(terminal *support.Terminal) {
	terminal.Send(typedSummary)
	terminal.WaitFor("the typed summary", showsAll(firstLine, secondLine))
}

func bottomRow(s support.Screen) string {
	rows := s.Rows()
	return rows[len(rows)-1]
}

// asking reports whether the bottom row offers y and n, the keys of a question.
func asking(s support.Screen) bool {
	hints := strings.Split(strings.TrimSpace(bottomRow(s)), "  ")
	offers := func(key string) bool {
		return slices.ContainsFunc(hints, func(hint string) bool { return strings.HasPrefix(hint, key+" ") })
	}
	return offers("y") && offers("n")
}

// pressButton moves the focus to the button named label with Tab and presses Enter. How a focused button
// looks is the program's choice, so it goes round all buttons once and takes the look that label has at
// one stop only.
func pressButton(t *testing.T, terminal *support.Terminal, label string) {
	t.Helper()
	var looks []string
	for len(looks) < len(buttons) {
		looks = append(looks, buttonLook(t, nextButton(t, terminal), label))
	}
	focused := slices.IndexFunc(looks, func(look string) bool {
		return len(slices.DeleteFunc(slices.Clone(looks), func(other string) bool { return other != look })) == 1
	})
	if focused < 0 {
		t.Fatalf("the look of %q does not show at which of %d presses of Tab it has the focus; screen:\n%s", label, len(buttons), terminal.Screen())
	}
	for range focused + 1 {
		nextButton(t, terminal)
	}
	if look := buttonLook(t, terminal.Screen(), label); look != looks[focused] {
		t.Fatalf("%q does not have the focus after a second round; screen:\n%s", label, terminal.Screen())
	}
	terminal.Send(support.KeyEnter)
}

// nextButton presses Tab until another button has the focus.
func nextButton(t *testing.T, terminal *support.Terminal) support.Screen {
	t.Helper()
	const stops = 4
	for range stops {
		before := focus(t, terminal.Screen())
		terminal.Send(support.KeyTab)
		screen := terminal.WaitFor("the focus somewhere else in Finish after Tab", func(s support.Screen) bool {
			return focus(t, s) != before
		})
		if onButton(screen) {
			return screen
		}
	}
	return terminal.WaitFor("a focused button after Tab", onButton)
}

func onButton(s support.Screen) bool { return strings.Contains(bottomRow(s), "enter use") }

// focus describes what has the focus in Finish by the hint for Tab, which each part words differently,
// and by the looks of the buttons. A blinking cursor or a message does not change it.
func focus(t *testing.T, s support.Screen) string {
	t.Helper()
	var out strings.Builder
	for _, hint := range []string{"tab comments", "tab buttons", "tab next"} {
		fmt.Fprint(&out, strings.Contains(bottomRow(s), hint))
	}
	for _, label := range buttons {
		out.WriteString(buttonLook(t, s, label))
	}
	return out.String()
}

// buttonLook describes the first cell of a button and the two cells before it.
func buttonLook(t *testing.T, s support.Screen, label string) string {
	t.Helper()
	for y, row := range s.Rows() {
		if !strings.Contains(row, "Discard review") || !strings.Contains(row, "Send review") {
			continue
		}
		for x := 2; x+len(label) <= len(s.Cells[y]); x++ {
			var text strings.Builder
			for _, cell := range s.Cells[y][x : x+len(label)] {
				text.WriteString(cell.Text)
			}
			if text.String() == label {
				return fmt.Sprintf("%+v", s.Cells[y][x-2:x+1])
			}
		}
	}
	t.Fatalf("no row of buttons with %q:\n%s", label, s)
	return ""
}
