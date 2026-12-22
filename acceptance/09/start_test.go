//go:build darwin

// Package start_test checks what rvw shows when a human starts it in a terminal: the terminal UI there,
// with the result printed after it closes or only to a redirected stdout, or the browser with --web.
package start_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	changedLine = "boils at once"
	commentBody = "Say for how long – 3 minutes?"
	insideRex   = "REX_BLOCK=b7"
	// humanComment is commentBody as the result shows it.
	humanComment = "\n### `kettle.txt`:2 (new)\n\n```\n" + changedLine + "\n```\n\n(human)\n> " + commentBody + "\n"
	agentSeed    = `{"comments":[{"target":"line","path":"teapot.txt","side":"new","line":2,"body":"Which leaves?"}]}`
	agentComment = "\n### `teapot.txt`:2 (new)\n\n```\nmore leaves\n```\n\n(agent)\n> Which leaves?\n"
)

var reviewURL = regexp.MustCompile(`http://127\.0\.0\.1:\d+/#token=[A-Za-z0-9]+`)

func TestHumanReviewsInTheirTerminal(t *testing.T) {
	t.Parallel()
	for name, env := range map[string][]string{"plain terminal": nil, "inside Rex": {insideRex}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := committedWorld(t)
			w.Env = env
			terminal := w.StartTerminal(support.TerminalOptions{}, support.BuildCurrent(t), "last")

			commentAndSend(t, terminal)
			if code := terminal.WaitExit(); code != 0 {
				t.Errorf("rvw exited %d after the review was sent, want 0", code)
			}
			screen := terminal.Screen()
			if screen.Alternate {
				t.Error("the terminal is still on the alternate screen after rvw ended")
			}
			if want := result(w, humanComment); !strings.Contains(screen.String()+"\n", want) {
				t.Errorf("the terminal after rvw ended:\n%s\nwant it to show:\n%s", screen, want)
			}
			checkNotCalled(t, w, "open", "rex")
		})
	}
}

func TestRedirectedResultStaysOffTheTerminal(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, script, comments string }{
		{name: "no seed", script: `"$0" last >review.md`, comments: humanComment},
		{name: "piped seed", script: `cat "$1" | "$0" last --seed - >review.md`, comments: humanComment + agentComment},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := committedWorld(t)
			seed := w.SeedFile("seed.json", agentSeed)
			terminal := w.StartTerminal(support.TerminalOptions{}, "/bin/sh", "-c", tc.script, support.BuildCurrent(t), seed)

			commentAndSend(t, terminal)
			if code := terminal.WaitExit(); code != 0 {
				t.Errorf("rvw exited %d after the review was sent, want 0", code)
			}
			data, err := os.ReadFile(filepath.Join(w.Repo, "review.md"))
			if err != nil {
				t.Fatal(err)
			}
			if got, want := string(data), result(w, tc.comments); got != want {
				t.Errorf("review.md = %q, want %q", got, want)
			}
			if raw := terminal.Raw(); strings.Contains(raw, "# Review") {
				t.Errorf("the terminal got the result that went to review.md; its output ends with %q", raw[max(0, len(raw)-600):])
			}
			checkNotCalled(t, w, "open")
		})
	}
}

func TestWebOpensTheBrowserForAHuman(t *testing.T) {
	t.Parallel()
	const settles = 2 * time.Second
	w := committedWorld(t)
	terminal := w.StartTerminal(support.TerminalOptions{}, support.BuildCurrent(t), "last", "--web")
	w.WaitCall("open")
	for deadline := time.Now().Add(settles); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if screen := terminal.Screen(); screen.Alternate || screen.Contains("kettle.txt") {
			t.Fatalf("the terminal shows the terminal UI with --web:\n%s", screen)
		}
	}
	terminal.Send(support.KeyCtrlC)
	terminal.WaitExit()

	raw := terminal.Raw()
	if !strings.Contains(raw, "rvw attach") {
		t.Errorf("the terminal does not name rvw attach:\n%s", raw)
	}
	checkOpenedOnce(t, w, reviewURL.FindString(raw))
	checkNotCalled(t, w, "rex")
}

func TestWebOpensTheBrowserForAnAgentInsideRex(t *testing.T) {
	t.Parallel()
	w := committedWorld(t)
	w.Write("kettle.txt", "water\nboils later\nsteam\n")
	w.Env = []string{insideRex}
	p := w.Start(support.BuildCurrent(t), "uncommitted", "--web")
	w.WaitCall("open")
	if reply := p.Do(support.Request{Method: http.MethodPost, Path: "/api/cancel"}); reply.Status >= http.StatusBadRequest {
		t.Fatalf("discard the review: status %d: %s", reply.Status, reply.Body)
	}
	p.WaitExit()

	if !strings.Contains(p.Stderr(), "rvw attach") {
		t.Errorf("stderr does not name rvw attach:\n%s", p.Stderr())
	}
	if out := p.Stdout() + p.Stderr(); strings.Contains(out, "kettle.txt") {
		t.Errorf("rvw wrote a file list with --web:\n%s", out)
	}
	checkOpenedOnce(t, w, "http://"+p.Address+"/#token="+p.Token)
	checkNotCalled(t, w, "rex")
}

// committedWorld has a last commit that changes two files. Its fake open and rex record their calls.
func committedWorld(t *testing.T) *support.World {
	t.Helper()
	w := support.NewWorld(t)
	for _, program := range []string{"open", "rex"} {
		w.RecordCalls(program)
	}
	w.Write("kettle.txt", "water\nboils slowly\nsteam\n")
	w.Write("teapot.txt", "leaves\n")
	w.Commit("base")
	w.Write("kettle.txt", "water\n"+changedLine+"\nsteam\n")
	w.Write("teapot.txt", "leaves\nmore leaves\n")
	w.Commit("change")
	return w
}

// result is the Markdown review of the last commit with comments, which are already rendered.
func result(w *support.World, comments string) string {
	return fmt.Sprintf("# Review\n\nSource: last commit (base %s, head %s)\n\n## Comments\n%s",
		w.Git("rev-parse", "HEAD~^{tree}")[:7], w.Git("rev-parse", "HEAD^{tree}")[:7], comments)
}

func commentAndSend(t *testing.T, terminal *support.Terminal) {
	t.Helper()
	list := terminal.WaitFor("the files of the last commit, with the list focused", func(s support.Screen) bool {
		return s.Contains("kettle.txt") && s.Contains("teapot.txt") && s.Contains(changedLine) && hint(s, "enter go to diff")
	})
	if !list.Alternate {
		t.Error("the terminal UI is not on the alternate screen")
	}
	terminal.Send(support.KeyTab)
	terminal.WaitFor("the diff with the focus", func(s support.Screen) bool { return hint(s, "tab list") })
	moveDownTo(terminal, changedLine)
	terminal.Send("c")
	terminal.WaitFor("an editor", func(s support.Screen) bool { return hint(s, "ctrl+s save") })
	terminal.Send(commentBody + support.KeyCtrlS)
	terminal.WaitFor("the saved comment", func(s support.Screen) bool {
		return s.Contains(commentBody) && hint(s, "? keys") && !hint(s, "ctrl+s save")
	})
	terminal.Send(support.KeyCtrlS)
	terminal.WaitFor("the Finish screen", func(s support.Screen) bool { return s.Contains("Finish review") })
	terminal.Send(support.KeyCtrlS)
}

func moveDownTo(terminal *support.Terminal, text string) {
	const limit = 10
	reached := func(s support.Screen) bool {
		_, row, _ := strings.Cut(s.String(), "▸")
		row, _, _ = strings.Cut(row, "\n")
		return strings.Contains(row, text)
	}
	for range limit {
		before := terminal.Screen()
		if reached(before) {
			return
		}
		terminal.Send(support.KeyDown)
		terminal.WaitFor("a change after Down", func(s support.Screen) bool { return s.String() != before.String() })
	}
	terminal.WaitFor("the cursor at "+text, reached)
}

// hint reports whether the bottom row holds text.
func hint(s support.Screen, text string) bool {
	rows := s.Rows()
	return strings.Contains(rows[len(rows)-1], text)
}

func checkNotCalled(t *testing.T, w *support.World, programs ...string) {
	t.Helper()
	for _, program := range programs {
		if got := w.Calls(program); len(got) != 0 {
			t.Errorf("rvw called %s with %q, want no call", program, got)
		}
	}
}

func checkOpenedOnce(t *testing.T, w *support.World, url string) {
	t.Helper()
	if got := w.Calls("open"); !slices.Equal(got, []string{url}) {
		t.Errorf("rvw called open with %q, want one call with the review URL %q", got, url)
	}
}
