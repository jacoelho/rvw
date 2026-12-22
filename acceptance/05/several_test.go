//go:build darwin

// Package several_test checks which running review rvw attach opens, what a review does when its only
// terminal is lost, and how rvw attach treats a review of another version.
package several_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

func TestChooseBetweenReviews(t *testing.T) {
	t.Parallel()
	w := support.NewWorld(t)
	w.Write("kettle.txt", "boils slowly\n")
	w.Commit("base")
	w.Write("teapot.txt", "leaves\n")
	w.Commit("change")
	w.Write("kettle.txt", "boils at once\n")
	binary := support.BuildCurrent(t)
	w.Start(binary, "last")
	w.Start(binary, "uncommitted")

	files := map[string]string{"last commit": "teapot.txt", "uncommitted changes": "kettle.txt"}
	for row, keys := range [][]string{{support.KeyEnter}, {support.KeyDown, support.KeyEnter}} {
		terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")
		list := terminal.WaitFor("a list with both reviews", func(s support.Screen) bool {
			return s.Contains("last commit") && s.Contains("uncommitted changes")
		})
		chosen, other := rowOrder(t, list)
		if row == 1 {
			chosen, other = other, chosen
		}
		for _, key := range keys {
			terminal.Send(key)
		}
		terminal.WaitFor(fmt.Sprintf("the review of the %s, with %s and without %s, after choosing row %d", chosen, files[chosen], files[other], row+1),
			func(s support.Screen) bool { return s.Contains(files[chosen]) && !s.Contains(files[other]) })
	}
}

// rowOrder returns the sources of the two listed reviews from the top.
func rowOrder(t *testing.T, list support.Screen) (first, second string) {
	t.Helper()
	last, _ := list.Find("last commit")
	uncommitted, _ := list.Find("uncommitted changes")
	switch {
	case last.Y < uncommitted.Y:
		return "last commit", "uncommitted changes"
	case last.Y > uncommitted.Y:
		return "uncommitted changes", "last commit"
	}
	t.Fatalf("both reviews are on one row:\n%s", list)
	return "", ""
}

func TestLostTerminalEndsReview(t *testing.T) {
	t.Parallel()
	binary := support.BuildCurrent(t)
	cases := []struct {
		lose func(*support.Terminal)
		name string
	}{
		{name: "killed", lose: (*support.Terminal).Kill},
		{name: "terminal closed", lose: (*support.Terminal).Close},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			const body = "Say how long it takes."
			w := changedWorld(t)
			p := w.Start(binary, "uncommitted")
			reply := p.Do(support.Request{
				Method: http.MethodPut, Path: "/api/comments/lost-terminal", Header: http.Header{"If-None-Match": {"*"}},
				Body: `{"target":{"target":"line","file":0,"side":"new","line":1},"body":"` + body + `"}`,
			})
			if reply.Status >= http.StatusBadRequest {
				t.Fatalf("save a comment: status %d: %s", reply.Status, reply.Body)
			}
			terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")
			terminal.WaitFor("the changed file", func(s support.Screen) bool { return s.Contains("kettle.txt") })

			lost := time.Now()
			tc.lose(terminal)
			if code := p.WaitExit(); code != 4 {
				t.Errorf("rvw exited %d after its only client was lost, want 4; stderr:\n%s", code, p.Stderr())
			}
			if took := time.Since(lost); took > 15*time.Second {
				t.Errorf("rvw ended %v after its only client was lost, want at most 15 s", took)
			}
			if got := p.Stdout(); got != "" {
				t.Errorf("stdout after the only client was lost = %q, want none", got)
			}
			if got := savedComments(t, w.Start(binary, "uncommitted")); len(got) != 1 || got[0] != body {
				t.Errorf("comments after the next start = %q, want only the saved %q", got, body)
			}
		})
	}
}

func TestAttachRefusesAnotherVersion(t *testing.T) {
	t.Parallel()
	older, newer := support.BuildNeighbours(t)
	w := changedWorld(t)
	p := w.Start(older, "uncommitted")
	stdout, stderr := filepath.Join(w.Root, "stdout"), filepath.Join(w.Root, "stderr")
	terminal := w.StartTerminal(support.TerminalOptions{},
		"/bin/sh", "-c", `exec "$0" attach >"$1" 2>"$2"`, newer, stdout, stderr)
	if code := terminal.WaitExit(); code != 1 {
		t.Errorf("rvw attach from another commit exited %d, want 1", code)
	}
	message, err := os.ReadFile(stderr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(string(message)), "another version") {
		t.Errorf("stderr of rvw attach does not say that another version started the review:\n%s", message)
	}
	if reply := p.Do(support.Request{Method: http.MethodGet, Path: "/api/status"}); reply.Status != http.StatusOK {
		t.Errorf("GET /api/status after the refusal: status %d: %s", reply.Status, reply.Body)
	}
	if reply := p.Do(support.Request{Method: http.MethodPost, Path: "/api/finish"}); reply.Status >= http.StatusBadRequest {
		t.Fatalf("finish the review after the refusal: status %d: %s", reply.Status, reply.Body)
	}
	if code := p.WaitExit(); code != 0 {
		t.Errorf("the review finished after the refusal exited %d, want 0; stderr:\n%s", code, p.Stderr())
	}
}

func changedWorld(t *testing.T) *support.World {
	t.Helper()
	w := support.NewWorld(t)
	w.Write("kettle.txt", "boils slowly\n")
	w.Commit("base")
	w.Write("kettle.txt", "boils at once\n")
	return w
}

func savedComments(t *testing.T, p *support.Process) []string {
	t.Helper()
	reply := p.Do(support.Request{Method: http.MethodGet, Path: "/api/session"})
	var session struct {
		Comments []struct {
			Body string `json:"body"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(reply.Body), &session); err != nil {
		t.Fatalf("GET /api/session: status %d: %v: %s", reply.Status, err, reply.Body)
	}
	bodies := make([]string, len(session.Comments))
	for i, c := range session.Comments {
		bodies[i] = c.Body
	}
	return bodies
}
