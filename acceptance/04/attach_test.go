//go:build darwin

// Package attach_test checks that rvw attach finds the running review of its worktree and shows it in
// the terminal, and that quitting there keeps the draft.
package attach_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

// quitLimit is the 10 s that rvw waits after its last client closed, and 5 s to end.
const quitLimit = 15 * time.Second

func TestAttachToReviewOfThisWorktree(t *testing.T) {
	t.Parallel()
	w := support.NewWorld(t)
	opened := filepath.Join(w.Root, "opened")
	w.FakeProgram("open", "#!/bin/sh\necho \"$@\" >>'"+opened+"'\n")
	w.Write("kettle.txt", "water\nboils slowly\nsteam\n")
	w.Write("teapot.txt", "leaves\n")
	w.Commit("base")
	linked := filepath.Join(w.Root, "linked")
	w.Git("worktree", "add", "-q", "-b", "other", linked)
	w.Write("../linked/saucer.txt", "porcelain\n")
	w.Git("-C", linked, "add", "-A")
	w.Git("-C", linked, "commit", "-q", "-m", "other work")
	w.Write("kettle.txt", "water\nboils at once\nsteam\n")
	w.Write("teapot.txt", "leaves\nmore leaves\n")

	binary := support.BuildCurrent(t)
	here := w.Start(binary, "uncommitted")
	there := w.StartIn(linked, binary, "last")
	for name, p := range map[string]*support.Process{"this": here, "the linked": there} {
		if !eventually(func() bool { return strings.Contains(p.Stderr(), "rvw attach") }) {
			t.Errorf("stderr of the rvw in %s worktree does not name rvw attach:\n%s", name, p.Stderr())
		}
	}

	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")
	screen := terminal.WaitFor("this worktree's files and the first file's changed lines",
		showsAll("kettle.txt", "teapot.txt", "- boils slowly", "+ boils at once"))
	for _, foreign := range []string{"saucer.txt", "porcelain"} {
		if screen.Contains(foreign) {
			t.Errorf("the terminal shows %q of the linked worktree:\n%s", foreign, screen)
		}
	}

	urls := []string{reviewURL(here), reviewURL(there)}
	slices.Sort(urls)
	openedURLs(t, opened, len(urls)) // rvw stops a call to open that still runs when the review ends.

	saveSummary(t, here, "Steep it longer.")
	if reply := here.Do(support.Request{Method: http.MethodPost, Path: "/api/finish"}); reply.Status >= http.StatusBadRequest {
		t.Fatalf("finish the review: status %d: %s", reply.Status, reply.Body)
	}
	if code := here.WaitExit(); code != 0 {
		t.Errorf("the finished rvw exited %d, want 0; stderr:\n%s", code, here.Stderr())
	}
	base := w.Git("rev-parse", "HEAD^{tree}")
	w.Git("add", "-A")
	head := w.Git("write-tree")
	want := fmt.Sprintf("# Review\n\nSource: uncommitted changes (base %s, head %s)\n\n## Summary\n\n> Steep it longer.\n", base[:7], head[:7])
	if got := here.Stdout(); got != want {
		t.Errorf("stdout of the finished rvw = %q, want %q", got, want)
	}

	if got := openedURLs(t, opened, len(urls)); !slices.Equal(got, urls) {
		t.Errorf("open was called with %q, want once with each of %q", got, urls)
	}
}

func TestAttachWithoutReview(t *testing.T) {
	t.Parallel()
	binary := support.BuildCurrent(t)
	cases := []struct {
		prepare func(t *testing.T, w *support.World)
		name    string
	}{
		{name: "never started", prepare: func(*testing.T, *support.World) {}},
		{name: "finished", prepare: func(t *testing.T, w *support.World) {
			t.Helper()
			p := w.Start(binary, "uncommitted")
			p.Do(support.Request{Method: http.MethodPost, Path: "/api/finish"})
			if code := p.WaitExit(); code != 0 {
				t.Fatalf("the finished rvw exited %d, want 0; stderr:\n%s", code, p.Stderr())
			}
		}},
		{name: "only in another worktree", prepare: func(t *testing.T, w *support.World) {
			t.Helper()
			linked := filepath.Join(w.Root, "linked")
			w.Git("worktree", "add", "-q", "-b", "other", linked)
			w.StartIn(linked, binary, "last")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := changedWorld(t)
			tc.prepare(t, w)
			stdout, stderr := filepath.Join(w.Root, "stdout"), filepath.Join(w.Root, "stderr")
			terminal := w.StartTerminal(support.TerminalOptions{},
				"/bin/sh", "-c", `exec "$0" attach >"$1" 2>"$2"`, binary, stdout, stderr)
			if code := terminal.WaitExit(); code != 1 {
				t.Errorf("rvw attach exited %d, want 1", code)
			}
			if got := readFile(t, stdout); got != "" {
				t.Errorf("stdout of rvw attach = %q, want none", got)
			}
			if got := readFile(t, stderr); !strings.Contains(strings.ToLower(got), "no review") {
				t.Errorf("stderr of rvw attach does not say that no review runs in this worktree:\n%s", got)
			}
		})
	}
}

func TestQuitAsksAndKeepsDraft(t *testing.T) {
	t.Parallel()
	binary := support.BuildCurrent(t)
	const summary = "Half a thought."

	t.Run("while another client is open", func(t *testing.T) {
		t.Parallel()
		w := changedWorld(t)
		p := w.Start(binary, "uncommitted")
		saveSummary(t, p, summary)
		terminal := attach(t, w, binary)
		declineQuit(t, terminal)
		askToQuit(t, terminal, support.KeyCtrlC)
		terminal.Send("y")
		terminal.WaitExit()

		for end := time.Now().Add(quitLimit); time.Now().Before(end); time.Sleep(time.Second) {
			if !p.Running() {
				break
			}
			if reply := p.Do(support.Request{Method: http.MethodGet, Path: "/api/status"}); reply.Status != http.StatusOK {
				t.Fatalf("GET /api/status after the terminal quit: status %d: %s", reply.Status, reply.Body)
			}
		}
		if !p.Running() {
			t.Errorf("rvw ended within %v of the terminal's quit although another client polled it; stderr:\n%s", quitLimit, p.Stderr())
		}
	})

	t.Run("as the only client", func(t *testing.T) {
		t.Parallel()
		w := changedWorld(t)
		p := w.Start(binary, "uncommitted")
		saveSummary(t, p, summary)
		terminal := attach(t, w, binary)
		declineQuit(t, terminal)
		askToQuit(t, terminal, support.KeyCtrlC)
		if !p.Running() {
			t.Fatalf("rvw ended before the terminal quit; stderr:\n%s", p.Stderr())
		}
		terminal.Send("y")
		terminal.WaitExit()
		quit := time.Now()
		if code := p.WaitExit(); code != 4 {
			t.Errorf("rvw exited %d after its last client quit, want 4; stderr:\n%s", code, p.Stderr())
		}
		if took := time.Since(quit); took > quitLimit {
			t.Errorf("rvw ended %v after its last client quit, want at most %v", took, quitLimit)
		}
		if got := p.Stdout(); got != "" {
			t.Errorf("stdout of the rvw whose last client quit = %q, want none", got)
		}

		resumed := w.Start(binary, "uncommitted")
		reply := resumed.Do(support.Request{Method: http.MethodGet, Path: "/api/session"})
		var session struct {
			Summary string `json:"summary"`
		}
		if err := json.Unmarshal([]byte(reply.Body), &session); err != nil {
			t.Fatalf("GET /api/session: status %d: %v: %s", reply.Status, err, reply.Body)
		}
		if session.Summary != summary {
			t.Errorf("summary after the next start = %q, want the saved %q", session.Summary, summary)
		}
	})
}

func TestFileListShowsFileAtCursor(t *testing.T) {
	t.Parallel()
	w := support.NewWorld(t)
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		w.Write(name, "unchanged\n")
	}
	w.Commit("base")
	w.Write("a.txt", "unchanged\napricot\n")
	w.Write("b.txt", "unchanged\nblueberry\n")
	w.Write("c.txt", "unchanged\ncherry \x1b]0;pwned\x07 stone\ncurrant \U0000202E bush\n")

	binary := support.BuildCurrent(t)
	w.Start(binary, "uncommitted")
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")

	lines := map[string][]string{
		"a.txt": {"+ apricot"},
		"b.txt": {"+ blueberry"},
		"c.txt": {"+ cherry <U+001B>]0;pwned<U+0007> stone", "+ currant <U+202E> bush"},
	}
	for presses, shown := range []string{"a.txt", "b.txt", "c.txt"} {
		if presses > 0 {
			terminal.Send(support.KeyDown)
		}
		terminal.WaitFor(fmt.Sprintf("the diff of %s and no other after Down %d times", shown, presses), func(s support.Screen) bool {
			for name, texts := range lines {
				for _, text := range texts {
					if s.Contains(text) != (name == shown) {
						return false
					}
				}
			}
			return true
		})
	}
	raw := terminal.Raw()
	for name, sequence := range map[string]string{"the title sequence": "\x1b]0;pwned", "U+202E": "\U0000202E"} {
		if at := strings.Index(raw, sequence); at >= 0 {
			t.Errorf("rvw wrote %s of the reviewed file to the terminal: %q", name, raw[max(0, at-40):min(len(raw), at+40)])
		}
	}
}

func TestPublicPackages(t *testing.T) {
	t.Parallel()
	const module = "github.com/jacoelho/rvw"
	list := exec.CommandContext(t.Context(), "go", "list", "./...")
	list.Dir = support.ModuleRoot(t)
	out, err := list.Output()
	if err != nil {
		t.Fatalf("go list ./...: %v", err)
	}
	var public []string
	for path := range strings.FieldsSeq(string(out)) {
		if !strings.Contains(path, "/internal/") && !strings.HasPrefix(path, module+"/acceptance/") {
			public = append(public, path)
		}
	}
	if want := []string{module + "/cmd/rvw", module + "/web"}; !slices.Equal(public, want) {
		t.Errorf("packages outside internal and acceptance = %q, want only %q", public, want)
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

func attach(t *testing.T, w *support.World, binary string) *support.Terminal {
	t.Helper()
	terminal := w.StartTerminal(support.TerminalOptions{}, binary, "attach")
	terminal.WaitFor("the changed file, its lines and the keys", showsAll("kettle.txt", "- boils slowly", "+ boils at once", "? keys"))
	return terminal
}

// askToQuit presses key and waits for a dialog: it takes every key, so its bottom row drops the hint that
// the review's own bottom row always has.
func askToQuit(t *testing.T, terminal *support.Terminal, key string) {
	t.Helper()
	terminal.Send(key)
	terminal.WaitFor(fmt.Sprintf("the quit question after %q", key), func(s support.Screen) bool {
		return s.Alternate && !s.Contains("? keys")
	})
}

func declineQuit(t *testing.T, terminal *support.Terminal) {
	t.Helper()
	before := terminal.Screen()
	askToQuit(t, terminal, "q")
	terminal.Send("n")
	terminal.WaitFor("the screen from before the quit question:\n"+before.String()+"\nafter declining", func(s support.Screen) bool {
		return s.String() == before.String()
	})
}

func showsAll(texts ...string) func(support.Screen) bool {
	return func(s support.Screen) bool {
		return !slices.ContainsFunc(texts, func(text string) bool { return !s.Contains(text) })
	}
}

func saveSummary(t *testing.T, p *support.Process, summary string) {
	t.Helper()
	reply := p.Do(support.Request{Method: http.MethodPut, Path: "/api/summary", Body: fmt.Sprintf(`{"summary":%q}`, summary)})
	if reply.Status != http.StatusNoContent {
		t.Fatalf("PUT /api/summary: status %d: %s", reply.Status, reply.Body)
	}
}

func reviewURL(p *support.Process) string { return "http://" + p.Address + "/#token=" + p.Token }

// openedURLs returns the sorted arguments of the calls to open. rvw does not wait for open, so it waits
// for as many calls as there should be.
func openedURLs(t *testing.T, path string, calls int) []string {
	t.Helper()
	var urls []string
	eventually(func() bool {
		data, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		urls = strings.Fields(string(data))
		return len(urls) >= calls
	})
	slices.Sort(urls)
	return urls
}

// eventually reports whether condition holds within 5 s.
func eventually(condition func() bool) bool {
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if condition() {
			return true
		}
	}
	return false
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
