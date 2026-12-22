//go:build darwin

// Package pane_test checks where an agent's review opens inside Rex and herdr: in a new pane beside the
// agent, which keeps the focus, or in the browser when the pane or the terminal UI does not start. The fakes
// of both programs record their calls, and the tests run the pane's command as those programs do.
package pane_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

const (
	changedLine = "boils at once"
	commentBody = "Say for how long – 3 minutes?"
	insideRex   = "REX_BLOCK=b7"
	herdrPane   = "w1:p23"
	// paneMark is in the environment of a pane only, so the list of processes shows which ones run there.
	paneMark = "ACCEPTANCE_PANE=beside-the-agent"
)

func TestReviewInARexPane(t *testing.T) {
	t.Parallel()
	const sendAfter = 15 * time.Second
	w := changedWorld(t)
	w.RecordArguments("rex", "")
	w.Env = []string{insideRex}
	p := w.Start(support.BuildCurrent(t), "uncommitted")

	call := w.WaitArguments("rex", "split")
	opened := time.Now()
	split := parseOptions(call[1:], map[string]string{"-b": "--block", "-c": "--cwd"},
		"--block", "--split", "--ratio", "--cwd")
	if got := split.values["--block"]; got != "b7" {
		t.Errorf("rex split is beside block %q, want b7", got)
	}
	if got, given := split.values["--split"]; given && got != "right" {
		t.Errorf("rex split has --split %q, want right", got)
	}
	if got, given := split.values["--ratio"]; given && !isNumber(got, 50) {
		t.Errorf("rex split has --ratio %q, want 50", got)
	}
	if focus, err := strconv.ParseBool(split.values["--focus"]); err != nil || focus {
		t.Errorf("rex split has --focus %q, want false", split.values["--focus"])
	}
	if got, given := split.values["--keep-open"]; given {
		t.Errorf("rex split has --keep-open %q, want the option absent", got)
	}

	w.Env = []string{"REX_BLOCK=b8", paneMark}
	pane := startIn(w, split.values["--cwd"], "/bin/zsh", "-l", "-c", commandLine(split.rest))
	comment(t, pane)
	checkTokenHidden(t, w, p, "rex")
	for time.Since(opened) < sendAfter {
		if got := w.Calls("open"); len(got) > 0 {
			t.Fatalf("rvw called open with %q %v after rex split, with the review open in the pane", got, time.Since(opened))
		}
		time.Sleep(50 * time.Millisecond)
	}
	send(pane)

	if code := p.WaitExit(); code != 0 {
		t.Errorf("rvw exited %d after the review was sent, want 0; stderr:\n%s", code, p.Stderr())
	}
	if got, want := p.Stdout(), result(w); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	pane.WaitExit()
	if got := w.Arguments("rex"); countCalls(got, "split") != 1 {
		t.Errorf("rvw called rex with %q, want one split", got)
	}
	checkNotCalled(t, w, "open")
}

func TestReviewInAHerdrPaneInsideRex(t *testing.T) {
	t.Parallel()
	const target = "w1:p1"
	w := changedWorld(t)
	w.RecordCalls("rex")
	fakeHerdr(w)
	dir := filepath.Join(w.Repo, "tea notes")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	w.Env = []string{insideRex, "HERDR_ENV=1", "HERDR_PANE_ID=" + target}
	p := w.StartIn(dir, support.BuildCurrent(t), "uncommitted")

	split := parseOptions(w.WaitArguments("herdr", "pane", "split")[2:], nil, "--pane", "--direction", "--ratio", "--cwd")
	_, current := split.values["--current"]
	if !current && split.values["--pane"] != target && !slices.Equal(split.rest, []string{target}) {
		t.Errorf("herdr pane split targets --pane %q or %q, want %s", split.values["--pane"], split.rest, target)
	}
	if got := split.values["--direction"]; got != "right" {
		t.Errorf("herdr pane split has --direction %q, want right", got)
	}
	if got := split.values["--ratio"]; !isNumber(got, 0.5) {
		t.Errorf("herdr pane split has --ratio %q, want 0.5", got)
	}
	if _, given := split.values["--no-focus"]; !given {
		t.Error("herdr pane split has no --no-focus")
	}

	run := w.WaitArguments("herdr", "pane", "run")[2:]
	if len(run) < 2 || run[0] != herdrPane {
		t.Fatalf("herdr pane run has the arguments %q, want the pane %s and a command", run, herdrPane)
	}
	w.Env = []string{insideRex, "HERDR_ENV=1", "HERDR_PANE_ID=" + herdrPane, paneMark}
	pane := startIn(w, split.values["--cwd"], "/bin/zsh", "-f")
	pane.Send(strings.Join(run[1:], " ") + support.KeyEnter)
	comment(t, pane)
	checkTokenHidden(t, w, p, "herdr")
	send(pane)

	p.WaitExit()
	if got, want := p.Stdout(), result(w); got != want {
		t.Errorf("stdout = %q, want %q; stderr:\n%s", got, want, p.Stderr())
	}
	waitPaneClosed(t, w, pane)
	checkNotCalled(t, w, "rex", "open")
}

func TestBrowserOpensWhenRexCannotSplit(t *testing.T) {
	t.Parallel()
	// pastTheFallback is longer than the 10 s after which rvw opens the browser for a pane without a terminal UI.
	const pastTheFallback = 12 * time.Second
	w := changedWorld(t)
	w.RecordArguments("rex", "echo 'no such block' >&2; exit 1")
	w.Env = []string{insideRex}
	p := w.Start(support.BuildCurrent(t), "uncommitted")
	w.WaitArguments("rex", "split")
	w.WaitCall("open")
	time.Sleep(pastTheFallback)
	post(t, p, "/api/finish")

	if code := p.WaitExit(); code != 0 {
		t.Errorf("rvw exited %d after the review was finished, want 0", code)
	}
	checkOpenedOnce(t, w, p)
	checkStderr(t, p, "no such block", "rvw attach")
}

func TestBrowserOpensWhenTheTerminalUIDoesNotStart(t *testing.T) {
	t.Parallel()
	const earliest, latest = 9 * time.Second, 15 * time.Second
	w := changedWorld(t)
	fakeHerdr(w)
	w.Env = []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"}
	started := time.Now()
	p := w.Start(support.BuildCurrent(t), "uncommitted")
	w.WaitArguments("herdr", "pane", "run")
	pane := time.Now()
	w.WaitCall("open")
	if waited := time.Since(started); waited < earliest {
		t.Errorf("rvw called open %v after its start, want no call in the first %v", waited, earliest)
	}
	if waited := time.Since(pane); waited > latest {
		t.Errorf("rvw called open %v after it started the pane, want a call within %v", waited, latest)
	}
	post(t, p, "/api/cancel")
	p.WaitExit()

	checkOpenedOnce(t, w, p)
	checkStderr(t, p, "did not start", "rvw attach")
}

// changedWorld has an uncommitted change to one file. Its fake open records its calls.
func changedWorld(t *testing.T) *support.World {
	t.Helper()
	w := support.NewWorld(t)
	w.RecordCalls("open")
	w.Write("kettle.txt", "water\nboils slowly\nsteam\n")
	w.Commit("base")
	w.Write("kettle.txt", "water\n"+changedLine+"\nsteam\n")
	return w
}

// fakeHerdr accepts every command. A split answers with the ID of the new pane, and nothing runs there.
func fakeHerdr(w *support.World) {
	w.RecordArguments("herdr", `[ "$1 $2" != "pane split" ] ||
	echo '{"id":"cli:pane:split","result":{"pane":{"pane_id":"`+herdrPane+`","focused":false}}}'`)
}

// options is a parsed command line: values by long option name, and the arguments that are no options.
// A switch without a value has the value "true".
type options struct {
	values map[string]string
	rest   []string
}

// parseOptions reads options up to "--" or the first argument that is none, and after a leading argument, such
// as the pane of herdr pane split. The names in valued take the next argument as their value unless "=" gives
// one; long maps short names to long ones.
func parseOptions(args []string, long map[string]string, valued ...string) options {
	parsed := options{values: map[string]string{}}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		parsed.rest, args = args[:1:1], args[1:]
	}
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		name, value, joined := strings.Cut(args[0], "=")
		args = args[1:]
		if name == "--" {
			break
		}
		if !strings.HasPrefix(name, "--") && len(name) > 2 {
			name, value, joined = name[:2], name[2:], true
		}
		if full, ok := long[name]; ok {
			name = full
		}
		switch {
		case joined:
		case slices.Contains(valued, name) && len(args) > 0:
			value, args = args[0], args[1:]
		default:
			value = "true"
		}
		parsed.values[name] = value
	}
	parsed.rest = append(parsed.rest, args...)
	return parsed
}

func isNumber(text string, want float64) bool {
	got, err := strconv.ParseFloat(text, 64)
	return err == nil && got == want
}

// commandLine is the shell line for a pane's command. One argument, or a first one that is quoted, is a shell
// line already; other arguments are words.
func commandLine(command []string) string {
	if len(command) < 2 || strings.ContainsAny(command[0], `'"\ `) {
		return strings.Join(command, " ")
	}
	words := make([]string, len(command))
	for i, word := range command {
		words[i] = "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	}
	return strings.Join(words, " ")
}

// startIn runs program on a new terminal in dir, which is the repository when empty.
func startIn(w *support.World, dir, program string, args ...string) *support.Terminal {
	if dir == "" {
		dir = w.Repo
	}
	return w.StartTerminal(support.TerminalOptions{}, "/bin/sh", append([]string{"-c", `cd "$0" && exec "$@"`, dir, program}, args...)...)
}

func comment(t *testing.T, pane *support.Terminal) {
	t.Helper()
	pane.WaitFor("the uncommitted change, with the list focused", func(s support.Screen) bool {
		return s.Alternate && s.Contains("kettle.txt") && s.Contains(changedLine) && hint(s, "enter go to diff")
	})
	pane.Send(support.KeyTab)
	pane.WaitFor("the diff with the focus", func(s support.Screen) bool { return hint(s, "tab list") })
	moveDownTo(pane, changedLine)
	pane.Send("c")
	pane.WaitFor("an editor", func(s support.Screen) bool { return hint(s, "ctrl+s save") })
	pane.Send(commentBody + support.KeyCtrlS)
	pane.WaitFor("the saved comment", func(s support.Screen) bool {
		return s.Contains(commentBody) && hint(s, "? keys") && !hint(s, "ctrl+s save")
	})
}

func send(pane *support.Terminal) {
	pane.Send(support.KeyCtrlS)
	pane.WaitFor("the Finish screen", func(s support.Screen) bool { return s.Contains("Finish review") })
	pane.Send(support.KeyCtrlS)
}

func moveDownTo(pane *support.Terminal, text string) {
	const limit = 10
	reached := func(s support.Screen) bool {
		_, row, _ := strings.Cut(s.String(), "▸")
		row, _, _ = strings.Cut(row, "\n")
		return strings.Contains(row, text)
	}
	for range limit {
		before := pane.Screen()
		if reached(before) {
			return
		}
		pane.Send(support.KeyDown)
		pane.WaitFor("a change after Down", func(s support.Screen) bool { return s.String() != before.String() })
	}
	pane.WaitFor("the cursor at "+text, reached)
}

// hint reports whether the bottom row holds text.
func hint(s support.Screen, text string) bool {
	rows := s.Rows()
	return strings.Contains(rows[len(rows)-1], text)
}

// result is the Markdown review of the uncommitted change with the human's comment. It stages the change to
// learn its tree, so it runs after the review.
func result(w *support.World) string {
	w.Git("add", "-A")
	return fmt.Sprintf("# Review\n\nSource: uncommitted changes (base %s, head %s)\n\n## Comments\n"+
		"\n### `kettle.txt`:2 (new)\n\n```\n%s\n```\n\n(human)\n> %s\n",
		w.Git("rev-parse", "HEAD^{tree}")[:7], w.Git("write-tree")[:7], changedLine, commentBody)
}

// checkTokenHidden reads the command line and environment of every process. It names a process that shows the
// token by its ID only, because the environment can hold secrets of whoever runs the tests.
func checkTokenHidden(t *testing.T, w *support.World, p *support.Process, host string) {
	t.Helper()
	if calls := fmt.Sprint(w.Arguments(host)); strings.Contains(calls, p.Token) {
		t.Errorf("the arguments of %s hold the session token: %s", host, calls)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	list, err := exec.CommandContext(ctx, "ps", "-axEww", "-o", "pid=,command=").Output()
	if err != nil {
		t.Fatalf("list the processes: %v", err)
	}
	paneSeen := false
	for process := range strings.Lines(string(list)) {
		paneSeen = paneSeen || strings.Contains(process, paneMark)
		if strings.Contains(process, p.Token) {
			t.Errorf("the command line or environment of process %s holds the session token", strings.Fields(process)[0])
		}
	}
	if !paneSeen {
		t.Error("ps shows no process with the environment of the pane, so it cannot show that the token is absent")
	}
}

func countCalls(calls [][]string, command string) int {
	count := 0
	for _, call := range calls {
		if call[0] == command {
			count++
		}
	}
	return count
}

func waitPaneClosed(t *testing.T, w *support.World, pane *support.Terminal) {
	t.Helper()
	const limit = 30 * time.Second
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if !pane.Running() {
			return
		}
		for _, call := range w.Arguments("herdr") {
			if len(call) > 2 && call[0] == "pane" && call[1] == "close" && slices.Contains(call[2:], herdrPane) {
				pane.Close()
				return
			}
		}
	}
	t.Errorf("%v after the review was sent, the pane's shell still runs and herdr pane close did not name %s; herdr calls: %q; screen:\n%s",
		limit, herdrPane, w.Arguments("herdr"), pane.Screen())
	pane.Kill()
}

func post(t *testing.T, p *support.Process, path string) {
	t.Helper()
	if reply := p.Do(support.Request{Method: http.MethodPost, Path: path}); reply.Status >= http.StatusBadRequest {
		t.Fatalf("POST %s: status %d: %s", path, reply.Status, reply.Body)
	}
}

func checkNotCalled(t *testing.T, w *support.World, programs ...string) {
	t.Helper()
	for _, program := range programs {
		if got := w.Calls(program); len(got) != 0 {
			t.Errorf("rvw called %s with %q, want no call", program, got)
		}
	}
}

func checkOpenedOnce(t *testing.T, w *support.World, p *support.Process) {
	t.Helper()
	if got, want := w.Calls("open"), "http://"+p.Address+"/#token="+p.Token; !slices.Equal(got, []string{want}) {
		t.Errorf("rvw called open with %q, want one call with the review URL %q", got, want)
	}
}

// checkStderr looks for text in the final messages, ignoring case.
func checkStderr(t *testing.T, p *support.Process, texts ...string) {
	t.Helper()
	stderr := strings.ToLower(p.Stderr())
	for _, text := range texts {
		if !strings.Contains(stderr, text) {
			t.Errorf("stderr does not contain %q:\n%s", text, p.Stderr())
		}
	}
}
