//go:build darwin

// Package start_test checks what rvw shows when a human starts it in a terminal: the terminal UI there,
// with the result printed after it closes or only to a redirected stdout.
package start_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
			w.CheckNotCalled("rex")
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
		})
	}
}

// committedWorld has a last commit that changes two files. Its fake rex records its calls.
func committedWorld(t *testing.T) *support.World {
	t.Helper()
	w := support.NewWorld(t)
	w.RecordCalls("rex")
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
		return s.Contains("kettle.txt") && s.Contains("teapot.txt") && s.Contains(changedLine) && support.InList(s)
	})
	if !list.Alternate {
		t.Error("the terminal UI is not on the alternate screen")
	}
	terminal.CommentOn(changedLine, commentBody)
	terminal.SendReview()
}
