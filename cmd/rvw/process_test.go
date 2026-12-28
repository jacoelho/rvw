//go:build darwin

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
	"github.com/jacoelho/rvw/internal/reviewclient"
)

// longLine is 603 bytes, so quoting it cuts 103 bytes.
var longLine = "// " + strings.Repeat("x", 600)

// featureWorld has main with a one-line a.go and a feature branch that grows a.go to 30 lines,
// line 3 of them long.
func featureWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.Write("a.go", "package a\n")
	w.Commit("base")
	w.Git("checkout", "-q", "-b", "feature")
	w.Write("a.go", featureLines())
	w.Commit("feature")
	return w
}

func featureLines() string {
	var b strings.Builder
	b.WriteString("package a\n")
	for i := 2; i <= 30; i++ {
		if i == 3 {
			b.WriteString(longLine + "\n")
			continue
		}
		fmt.Fprintf(&b, "// line %d\n", i)
	}
	return b.String()
}

// quotedCode is what the result quotes for range new 1-25 of a.go: 20 lines, line 3 cut.
func quotedCode() []string {
	lines := strings.Split(featureLines(), "\n")[:20]
	lines[2] = longLine[:500]
	return lines
}

const agentRangeSeed = `{"comments":[{"target":"range","path":"a.go","side":"new","start":1,"end":25,"body":"Check this block."}]}`

// reviewFeature adds a review comment, a file comment and a summary through the API.
func reviewFeature(p *proc, summary string) {
	p.t.Helper()
	p.CreateComment("h1", `{"target":{"target":"review"},"body":"Overall comment."}`)
	p.CreateComment("h2", `{"target":{"target":"file","file":0},"body":"File comment."}`)
	p.PutSummary(summary)
}

type finishReply struct {
	Markdown  string `json:"markdown"`
	Error     string `json:"error"`
	Delivered bool   `json:"delivered"`
}

func (p *proc) finish() finishReply {
	p.t.Helper()
	var r finishReply
	if err := json.Unmarshal([]byte(p.Must(http.MethodPost, "/api/finish", "", http.StatusOK)), &r); err != nil {
		p.t.Fatal(err)
	}
	return r
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestFinishPrintsMarkdown checks that, when stdout is a regular file, it receives exactly the
// Markdown result, and only at finish.
func TestFinishPrintsMarkdown(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	seed := w.SeedFile("seed.json", agentRangeSeed)
	out, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()

	p := w.startTo(out, "branch", "main", "--seed", seed)
	reviewFeature(p, "Looks good.")
	if got := readFile(t, out.Name()); got != "" {
		t.Fatalf("stdout before finish: %q", got)
	}
	reply := p.finish()
	p.expectExit(0)

	want := featureMarkdown(w)
	if got := readFile(t, out.Name()); got != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
	}
	if !reply.Delivered || reply.Markdown != want {
		t.Errorf("finish reply %+v, want delivered with the printed Markdown", reply)
	}
	if resumed, _ := w.inspectDraft("branch", "main"); resumed {
		t.Error("the draft survived a delivered finish")
	}
}

// featureMarkdown is the Markdown result of `rvw branch main --seed` with agentRangeSeed in
// featureWorld after reviewFeature(p, "Looks good.").
func featureMarkdown(w *world) string {
	w.t.Helper()
	// Every written text, summary and comment bodies alike, is a block quote under its author.
	return fmt.Sprintf("# Review\n\n"+
		"Source: branch main..HEAD (base %s, head %s)\n\n"+
		"## Summary\n\n> Looks good.\n\n"+
		"## Comments\n\n"+
		"### Review\n\n(human)\n> Overall comment.\n\n"+
		"### `a.go` (file)\n\n(human)\n> File comment.\n\n"+
		"### `a.go`:1-25 (new)\n\n```\n%s\n```\n\n"+
		"… 5 more lines; 103 bytes cut from long lines not shown\n\n"+
		"(agent)\n> Check this block.\n",
		w.Git("rev-parse", "main^{tree}")[:7], w.Git("rev-parse", "HEAD^{tree}")[:7],
		strings.Join(quotedCode(), "\n"))
}

// TestFinishPrintsJSON checks that, with --json, stdout is one compact JSON document with its
// members in a fixed order, then a newline.
func TestFinishPrintsJSON(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	seed := w.SeedFile("seed.json", agentRangeSeed)
	out, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	p := w.startTo(out, "branch", "main", "--json", "--seed", seed)
	reviewFeature(p, "Needs work.")
	p.finish()
	p.expectExit(0)

	code := make([]string, 0, 20)
	for _, l := range quotedCode() {
		code = append(code, `"`+l+`"`) // ASCII without quotes or backslashes
	}
	want := `{` +
		`"source":{"kind":"branch","branch":"main","uncommitted":false},` +
		`"base_tree":"` + w.Git("rev-parse", "main^{tree}") + `",` +
		`"head_tree":"` + w.Git("rev-parse", "HEAD^{tree}") + `",` +
		`"summary":"Needs work.",` +
		`"comments":[` +
		`{"author":"human","target":"review","body":"Overall comment."},` +
		`{"author":"human","target":"file","path":"a.go","body":"File comment."},` +
		`{"author":"agent","target":"range","path":"a.go","side":"new","start":1,"end":25,` +
		`"code":[` + strings.Join(code, ",") + `],"code_omitted_lines":5,"code_omitted_bytes":103,` +
		`"body":"Check this block."}]}` + "\n"
	if got := readFile(t, out.Name()); got != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
	}
}

// TestFinishToPipe covers finishing to a pipe: an agent usually reads rvw's stdout through a
// pipe, and the result must arrive there whole with exit 0.
func TestFinishToPipe(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	p := w.start("last", "--json")
	reply := p.finish()
	if code := p.WaitExit(); code != 0 {
		t.Fatalf("exit %d, want 0; finish reply %+v; stderr:\n%s", code, reply, p.Stderr())
	}
	want := `{"source":{"kind":"last","uncommitted":false},` +
		`"base_tree":"` + w.Git("rev-parse", "HEAD~1^{tree}") + `","head_tree":"` + w.Git("rev-parse", "HEAD^{tree}") + `",` +
		`"summary":"","comments":[]}` + "\n"
	if got := p.Stdout(); got != want {
		t.Errorf("stdout %q, want %q", got, want)
	}
}

// TestFinishWithAnUndeletableDraft: a draft that cannot be deleted after delivery does not turn a
// delivered result into a failure. rvw exits 0 with the whole result and names the draft on stderr.
func TestFinishWithAnUndeletableDraft(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	w := featureWorld(t)
	p := w.start("last")
	p.CreateComment("h1", `{"target":{"target":"review"},"body":"Delivered anyway."}`)
	dir, draft := w.draftDir(), w.draft()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	reply := p.finish()
	p.expectExit(0)
	if !reply.Delivered || !strings.Contains(reply.Markdown, "Delivered anyway.") {
		t.Errorf("finish reply %+v; want delivered with the comment", reply)
	}
	if got := p.Stdout(); got != reply.Markdown {
		t.Errorf("stdout %q; want exactly the result %q", got, reply.Markdown)
	}
	if !strings.Contains(p.Stderr(), draft) {
		t.Errorf("stderr does not name the draft %s:\n%s", draft, p.Stderr())
	}
}

// TestCancel checks that cancel exits 3 with nothing on stdout and no draft.
func TestCancel(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	p := w.start("last")
	p.PutSummary("draft")
	p.Must(http.MethodPost, "/api/cancel", "", http.StatusNoContent)
	p.expectExit(3)
	if out := p.Stdout(); out != "" {
		t.Errorf("stdout after cancel: %q", out)
	}
	if resumed, s := w.inspectDraft("last"); resumed || s.Summary != "" {
		t.Errorf("after cancel the next run resumed=%v with summary %q", resumed, s.Summary)
	}
}

func TestLastTerminalClosed(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	p := w.start("last")
	p.PutSummary("kept after close")
	client, err := reviewclient.New("http://" + p.Address + "/#token=" + p.Token)
	if err != nil {
		t.Fatal(err)
	}
	ctx, leave := context.WithTimeout(t.Context(), time.Second)
	defer leave()
	if err := client.Hold(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the client's connection ended: %v", err)
	}
	left := time.Now()

	p.expectExit(exitClosed)
	if took := time.Since(left); took < 9*time.Second || took > 15*time.Second {
		t.Errorf("rvw exited %v after the last client left, want after the 10 s grace and within 15 s", took)
	}
	if out := p.Stdout(); out != "" {
		t.Errorf("stdout after the last client left: %q", out)
	}
	draft := w.draft()
	const closedMsg = "the terminal UI was closed; saved draft changes are kept"
	if rec, ok := logRecord(p.Stderr(), closedMsg); !ok || rec["draft"] != draft {
		t.Errorf("stderr lacks %q naming draft %s:\n%s", closedMsg, draft, p.Stderr())
	}
	if resumed, s := w.inspectDraft("last"); !resumed || s.Summary != "kept after close" {
		t.Errorf("the next run resumed=%v with summary %q", resumed, s.Summary)
	}
}

// TestSignalsKeepDraft checks that SIGINT exits 130 and SIGTERM 143; the draft survives and is
// restored on the next run, which ignores the seed instead of adding its comments again.
func TestSignalsKeepDraft(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	seed := w.SeedFile("seed.json", agentRangeSeed)
	args := []string{"branch", "main", "--seed", seed}

	p := w.start(args...)
	p.PutSummary("before restore")
	p.Must(http.MethodPut, "/api/viewed", `{"files":[0],"viewed":true}`, http.StatusNoContent)
	p.interrupt()
	if out := p.Stdout(); out != "" {
		t.Errorf("stdout after SIGINT: %q", out)
	}

	p = w.start(args...)
	if !strings.Contains(p.Stderr(), resumedNotice) {
		t.Errorf("rerun did not resume the draft; stderr:\n%s", p.Stderr())
	}
	if _, ok := logRecord(p.Stderr(), "the seed's comments were ignored because a draft exists"); !ok {
		t.Errorf("rerun with --seed did not say the seed's comments were ignored; stderr:\n%s", p.Stderr())
	}
	s := p.session()
	if s.Summary != "before restore" || len(s.Viewed) != 1 || s.Viewed[0] != 0 || len(s.Comments) != 1 {
		t.Errorf("restored session: summary %q, viewed %v, %d comments; want the saved summary, [0], the one seeded comment",
			s.Summary, s.Viewed, len(s.Comments))
	}
	p.PutSummary("after restore")
	p.Signal(syscall.SIGTERM)
	if code := p.WaitExit(); code != 143 {
		t.Fatalf("SIGTERM: exit %d, want 143; stderr:\n%s", code, p.Stderr())
	}

	resumed, s := w.inspectDraft(args...)
	if !resumed || s.Summary != "after restore" {
		t.Errorf("after SIGTERM: resumed=%v summary %q", resumed, s.Summary)
	}
}

// TestInvalidSeedWithDraft checks that an invalid seed fails even when a draft exists and the
// seed would be ignored.
func TestInvalidSeedWithDraft(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	p := w.start("branch", "main")
	p.PutSummary("kept")
	p.interrupt()

	bad := w.SeedFile("bad.json", `{"comments":[{"target":"line","path":"a.go","side":"new","line":31,"body":"past the end"}]}`)
	p = w.run("branch", "main", "--seed", bad)
	if code := p.WaitExit(); code != 1 {
		t.Errorf("exit %d, want 1; stderr:\n%s", code, p.Stderr())
	}
	if _, ok := logRecord(p.Stderr(), "review started"); ok {
		t.Errorf("an invalid seed still served a review; stderr:\n%s", p.Stderr())
	}
	if resumed, s := w.inspectDraft("branch", "main"); !resumed || s.Summary != "kept" {
		t.Errorf("the draft changed: resumed=%v summary %q", resumed, s.Summary)
	}
}

// TestSeedStepPaths covers REQ-CMT-014 through rvw: a step path that names no changed file fails
// a fresh run, and on a restored draft it is dropped and named on stderr.
func TestSeedStepPaths(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	seed := w.SeedFile("steps.json", `{"steps":[{"title":"Feature","files":["a.go","gone.go"]}]}`)
	p := w.run("branch", "main", "--seed", seed)
	if code := p.WaitExit(); code != 1 || !strings.Contains(p.Stderr(), `gone.go`) {
		t.Errorf("fresh run: exit %d, want 1 naming gone.go; stderr:\n%s", code, p.Stderr())
	}

	p = w.start("branch", "main")
	p.PutSummary("kept")
	p.interrupt()
	p = w.start("branch", "main", "--seed", seed)
	rec, ok := logRecord(p.Stderr(), "review step and diagram node paths that name no changed file were dropped")
	if !ok || !strings.Contains(rec["paths"], "gone.go") || strings.Contains(rec["paths"], "a.go") {
		t.Errorf("restored run did not name gone.go alone as dropped (%v); stderr:\n%s", rec, p.Stderr())
	}
	var s struct {
		Steps []struct {
			Title string `json:"title"`
			Files []int  `json:"files"`
		} `json:"steps"`
	}
	p.Get("/api/session", &s)
	if len(s.Steps) != 1 || s.Steps[0].Title != "Feature" || !slices.Equal(s.Steps[0].Files, []int{0}) {
		t.Errorf("restored steps %+v, want Feature with a.go", s.Steps)
	}
	p.Signal(syscall.SIGINT)
	p.WaitExit()
}

// TestCorruptDraftMovedAside checks that a saved draft that cannot be read is moved aside
// with its bytes intact, stderr names where it went, and the run starts fresh from the seed.
func TestCorruptDraftMovedAside(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	p := w.start("branch", "main")
	p.PutSummary("to be lost")
	p.interrupt()

	dir, draft := w.draftDir(), w.draft()
	const corrupt = "{not json"
	if err := os.WriteFile(draft, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}

	p = w.start("branch", "main", "--seed", w.SeedFile("seed.json", agentRangeSeed))
	stderr := p.Stderr()
	rec, ok := logRecord(stderr, "the saved draft could not be restored and was moved aside")
	if !ok {
		t.Fatalf("stderr does not say the draft could not be restored:\n%s", stderr)
	}
	aside := rec["path"]
	if filepath.Dir(aside) != dir {
		t.Fatalf("the notice names %q, not a path under %s:\n%s", aside, dir, stderr)
	}
	if aside == draft {
		t.Fatalf("the draft was not moved: notice names %s", aside)
	}
	if got := readFile(t, aside); got != corrupt {
		t.Errorf("%s holds %q, want the corrupt draft's bytes %q", aside, got, corrupt)
	}
	if data, err := os.ReadFile(draft); err == nil && string(data) == corrupt {
		t.Errorf("%s still holds the corrupt draft", draft)
	}
	if strings.Contains(stderr, resumedNotice) {
		t.Errorf("the run says it resumed a draft:\n%s", stderr)
	}
	s := p.session()
	if s.Summary != "" || len(s.Comments) != 1 || s.Comments[0].Author != "agent" || s.Comments[0].Body != "Check this block." {
		t.Errorf("session after moving the draft aside: summary %q, comments %+v; want only the seeded comment",
			s.Summary, s.Comments)
	}
	p.interrupt()
}

// TestClosedStdout checks that, when stdout's reader has gone, finish reports the failed
// delivery, rvw exits 1 and keeps the draft.
func TestClosedStdout(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	served, stdout := w.StartWithPipe(rvwBin, "last")
	p := &proc{Process: served, t: t}
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}
	p.PutSummary("kept")
	reply := p.finish()
	if reply.Delivered || reply.Error == "" {
		t.Errorf("finish reply %+v, want a reported delivery failure", reply)
	}
	p.expectExit(1)
	if resumed, s := w.inspectDraft("last"); !resumed || s.Summary != "kept" {
		t.Errorf("after a failed delivery: resumed=%v summary %q; want the draft kept", resumed, s.Summary)
	}
}

// fullPipe returns a pipe that holds filler bytes, so that a write blocks until the test reads.
func fullPipe(t *testing.T) (r, w *os.File, filler int) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if err := w.SetWriteDeadline(time.Now().Add(200 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	for chunk := make([]byte, 4096); err == nil; {
		var n int
		n, err = w.Write(chunk)
		filler += n
	}
	if err := w.SetWriteDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	return r, w, filler
}

// finishBlocked finishes a review whose stdout is a full pipe, and returns once the delivery is blocked on
// it. The channel receives the status of the finish, or -1 when rvw did not answer.
func (p *proc) finishBlocked() <-chan int {
	p.t.Helper()
	req, err := http.NewRequestWithContext(p.t.Context(), http.MethodPost, "http://"+p.Address+"/api/finish", http.NoBody)
	if err != nil {
		p.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.Token)
	req.Header.Set("Origin", "http://"+p.Address)
	req.Header.Set("Rvw-Generation", "1")
	summary := fmt.Sprintf(`{"summary":%q}`, p.session().Summary)
	finished := make(chan int, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			finished <- -1
			return
		}
		_ = resp.Body.Close()
		finished <- resp.StatusCode
	}()
	// Mutations answer 410 once finish has begun; repeating the saved summary changes nothing before
	// then. Building this result takes microseconds, so after the pause delivery has started and is
	// blocked on the full pipe.
	p.WaitFor("the finish started", func() bool {
		return p.Do(support.Request{Method: http.MethodPut, Path: "/api/summary", Body: summary}).Status == http.StatusGone
	})
	time.Sleep(100 * time.Millisecond)
	return finished
}

// TestSignalDuringDelivery checks that a signal arriving while the result is
// being written does not interrupt the review. The delivery decides the outcome, so a delivery
// that completes exits 0 with the whole result rather than 130 with part of it.
func TestSignalDuringDelivery(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	r, wr, filler := fullPipe(t)
	p := w.startTo(wr, "last", "--json")
	if err := wr.Close(); err != nil {
		t.Fatal(err)
	}
	finished := p.finishBlocked()
	p.Signal(syscall.SIGINT)
	// Give the signal time to reach the server before the delivery unblocks. Too short a wait
	// lets the test pass vacuously, never fail spuriously.
	time.Sleep(300 * time.Millisecond)

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	p.expectExit(0)
	if status := <-finished; status != http.StatusOK {
		t.Errorf("finish status %d, want 200", status)
	}
	want := `{"source":{"kind":"last","uncommitted":false},` +
		`"base_tree":"` + w.Git("rev-parse", "HEAD~1^{tree}") + `","head_tree":"` + w.Git("rev-parse", "HEAD^{tree}") + `",` +
		`"summary":"","comments":[]}` + "\n"
	if len(out) < filler || string(out[filler:]) != want {
		t.Errorf("stdout after the %d filler bytes: %q; want %q", filler, out[min(filler, len(out)):], want)
	}
	if resumed, _ := w.inspectDraft("last"); resumed {
		t.Error("a delivered review left a draft")
	}
}

// secondSignalLimit bounds the exit after a second signal while Shutdown is held, well inside the
// server's 5-second shutdown timeout.
const secondSignalLimit = 3 * time.Second

// TestSecondSignalAfterDelivery: a second signal after the result was delivered, while Shutdown is
// still waiting, exits 0 with the whole result and reports no failure.
func TestSecondSignalAfterDelivery(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	seed := w.SeedFile("seed.json", agentRangeSeed)
	p := w.start("branch", "main", "--seed", seed)
	reviewFeature(p, "Looks good.")
	want := featureMarkdown(w)
	p.holdShutdown()
	p.finish()
	p.WaitFor("the result was delivered", func() bool { return p.Stdout() == want })
	p.signalTwice("second signal after delivery", syscall.SIGINT, 0, secondSignalLimit)
	if got := p.Stdout(); got != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
	}
	for _, bad := range []string{"interrupted", "draft is kept", "stopped while writing"} {
		if strings.Contains(p.Stderr(), bad) {
			t.Errorf("stderr reports %q after a delivered review:\n%s", bad, p.Stderr())
		}
	}
	if resumed, _ := w.inspectDraft("branch", "main"); resumed {
		t.Error("the draft survived a delivered review")
	}
}

// TestSecondSignalAfterCancel: a second signal after a cancel, while Shutdown is still waiting,
// exits 3 with nothing on stdout and no draft (REQ-SES-005).
func TestSecondSignalAfterCancel(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	p := w.start("last")
	p.PutSummary("draft")
	p.holdShutdown()
	p.Must(http.MethodPost, "/api/cancel", "", http.StatusNoContent)
	p.signalTwice("second signal after cancel", syscall.SIGINT, 3, secondSignalLimit)
	if out := p.Stdout(); out != "" {
		t.Errorf("stdout after cancel: %q", out)
	}
	if n := countRecords(p.Stderr(), "review cancelled"); n != 1 {
		t.Errorf("stderr reports the cancel %d times; want once:\n%s", n, p.Stderr())
	}
	if resumed, _ := w.inspectDraft("last"); resumed {
		t.Error("the draft survived a cancel")
	}
}

// TestSecondSignalDuringDelivery: a second signal while the result is being written exits 1 and
// keeps the draft, since part of the result may be on stdout (REQ-SES-007). The design it replaced
// also exited 1 here; the test guards against mapping an undelivered review to the signal status.
func TestSecondSignalDuringDelivery(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	_, wr, _ := fullPipe(t)
	p := w.startTo(wr, "last")
	if err := wr.Close(); err != nil {
		t.Fatal(err)
	}
	p.PutSummary("kept")
	draft := w.draft()
	p.finishBlocked()
	p.signalTwice("second signal during delivery", syscall.SIGINT, 1, 10*time.Second)
	const keptMsg = "the review result was not delivered; the draft is kept"
	if rec, ok := logRecord(p.Stderr(), keptMsg); !ok || rec["draft"] != draft {
		t.Errorf("stderr does not say %q naming draft %s:\n%s", keptMsg, draft, p.Stderr())
	}
	if resumed, s := w.inspectDraft("last"); !resumed || s.Summary != "kept" {
		t.Errorf("after a second signal during delivery: resumed=%v summary %q; want the draft kept", resumed, s.Summary)
	}
}

// startIdleHeld starts a review with a saved draft and a held Shutdown.
func startIdleHeld(t *testing.T) (*world, *proc) {
	t.Helper()
	w := featureWorld(t)
	p := w.start("last")
	p.PutSummary("kept")
	p.holdShutdown()
	return w, p
}

// TestSecondSignalWhileIdle: a second signal before any finish exits with the signal status,
// writes nothing and keeps the draft. It passes on the design it replaced too; it guards the
// interrupted path.
func TestSecondSignalWhileIdle(t *testing.T) {
	t.Parallel()
	w, p := startIdleHeld(t)
	p.signalTwice("second signal while idle", syscall.SIGINT, 130, secondSignalLimit)
	if out := p.Stdout(); out != "" {
		t.Errorf("stdout after the signals: %q", out)
	}
	if resumed, s := w.inspectDraft("last"); !resumed || s.Summary != "kept" {
		t.Errorf("after two signals: resumed=%v summary %q; want the draft kept", resumed, s.Summary)
	}
}

// TestSecondSignalMixedWhileIdle: the first signal decides the signal status, so SIGINT then
// SIGTERM exits 130.
func TestSecondSignalMixedWhileIdle(t *testing.T) {
	t.Parallel()
	_, p := startIdleHeld(t)
	p.signalTwice("SIGINT then SIGTERM while idle", syscall.SIGTERM, 130, secondSignalLimit)
}

func TestSecondInstance(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	first := w.start("branch", "main")

	second := w.run("branch", "main")
	if code := second.WaitExit(); code != 1 {
		t.Errorf("second instance exit %d, want 1", code)
	}
	worktree := w.Git("rev-parse", "--show-toplevel")
	if stderr := second.Stderr(); !stderrSays(stderr, "rvw attach") || !stderrSays(stderr, worktree) {
		t.Errorf("second instance stderr does not say to run rvw attach in %s:\n%s", worktree, stderr)
	}

	other := w.start("last")
	other.Must(http.MethodPost, "/api/cancel", "", http.StatusNoContent)
	if code := other.WaitExit(); code != 3 {
		t.Errorf("other snapshot exit %d, want 3", code)
	}
	first.Must(http.MethodPost, "/api/cancel", "", http.StatusNoContent)
	if code := first.WaitExit(); code != 3 {
		t.Errorf("first instance exit %d, want 3", code)
	}
}

// repoState captures everything a review must leave untouched (NFR: refs, index, worktree,
// configuration).
func (w *world) repoState() map[string]string {
	w.t.Helper()
	gitDir := filepath.Join(w.Repo, ".git")
	st := map[string]string{
		"status": w.Git("--no-optional-locks", "status", "--porcelain=v2", "--branch", "--untracked-files=all"),
		// Retention refs are the one ref change a finished session makes (INV-PLAT-004).
		"refs":   w.Git("for-each-ref", "--format=%(refname) %(objectname)", "--exclude=refs/rvw/"),
		"index":  readFile(w.t, filepath.Join(gitDir, "index")),
		"HEAD":   readFile(w.t, filepath.Join(gitDir, "HEAD")),
		"config": readFile(w.t, filepath.Join(gitDir, "config")),
	}
	err := filepath.WalkDir(w.Repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == gitDir {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		rel, _ := filepath.Rel(w.Repo, path)
		st["file "+rel] = info.Mode().String() + " " + hex.EncodeToString(sum[:]) + " " + info.ModTime().String()
		return nil
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return st
}

// TestRepositoryUnchanged checks that a full session over committed, staged, unstaged and
// untracked changes leaves refs outside refs/rvw/, index, worktree and configuration as they were,
// and adds one retention ref.
func TestRepositoryUnchanged(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	w.Write("staged.txt", "staged\n")
	w.Git("add", "staged.txt")
	w.Write("a.go", featureLines()+"// unstaged\n")
	w.Write("untracked.txt", "untracked\n")
	before := w.repoState()

	// A regular file: delivery to a pipe is TestFinishPrintsJSON's concern.
	out, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	p := w.startTo(out, "branch", "main", "--uncommitted")
	p.Must(http.MethodGet, "/api/file?i=0", "", http.StatusOK)
	p.CreateComment("c1", `{"target":{"target":"line","file":0,"side":"new","line":31},"body":"Why?"}`)
	p.Must(http.MethodPut, "/api/viewed", `{"files":[0],"viewed":true}`, http.StatusNoContent)
	p.finish()
	p.expectExit(0)

	after := w.repoState()
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed:\nbefore %q\nafter  %q", k, v, after[k])
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			t.Errorf("%s appeared", k)
		}
	}
	if refs := strings.Fields(w.Git("for-each-ref", "--format=%(refname)", "refs/rvw/")); len(refs) != 1 {
		t.Errorf("retention refs %q, want one", refs)
	}
}

// TestArguments checks that usage errors exit 2 with the usage text, help exits 0, and the token
// after branch is the base ref when it starts with "-" but is not an option.
func TestArguments(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	for _, c := range []struct {
		args      []string
		message   string // on stderr, when set
		absent    string // not on stderr, when set
		code      int
		wantUsage bool
	}{
		{args: nil, code: 2, wantUsage: true},
		{args: []string{"bogus"}, code: 2, wantUsage: true},
		{args: []string{"last", "extra"}, code: 2, wantUsage: true},
		{args: []string{"last", "--uncommitted"}, code: 2, wantUsage: true},
		{args: []string{"uncommitted", "--uncommitted"}, code: 2, wantUsage: true},
		{args: []string{"last", "--frobnicate"}, code: 2, wantUsage: true},
		{args: []string{"last", "--seed"}, code: 2, wantUsage: true},
		{args: []string{"last", "--seed="}, code: 2, wantUsage: true},
		{args: []string{"branch", ""}, code: 2, wantUsage: true, message: "branch needs a base ref"},
		{args: []string{"-h"}, code: 0, wantUsage: true},
		{args: []string{"--help"}, code: 0, wantUsage: true},
		{args: []string{"branch", "main", "-h"}, code: 0, wantUsage: true},
		{args: []string{"branch", "--help"}, code: 0, wantUsage: true},
		// -x is not an option, so it is the base ref; it names no commit, so resolving fails.
		{args: []string{"branch", "-x"}, code: 1, wantUsage: false, message: `base ref "-x"`, absent: "unknown option"},
	} {
		p := w.run(c.args...)
		code := p.WaitExit()
		stderr := p.Stderr()
		if code != c.code {
			t.Errorf("rvw %v: exit %d, want %d; stderr:\n%s", c.args, code, c.code, stderr)
		}
		if got := strings.Contains(stderr, "Usage:"); got != c.wantUsage {
			t.Errorf("rvw %v: usage on stderr = %v, want %v; stderr:\n%s", c.args, got, c.wantUsage, stderr)
		}
		if !stderrSays(stderr, c.message) {
			t.Errorf("rvw %q: stderr does not say %q:\n%s", c.args, c.message, stderr)
		}
		if c.absent != "" && strings.Contains(stderr, c.absent) {
			t.Errorf("rvw %q: stderr says %q:\n%s", c.args, c.absent, stderr)
		}
		if out := p.Stdout(); out != "" {
			t.Errorf("rvw %v wrote stdout %q", c.args, out)
		}
	}
}

// originHeadWorld is featureWorld with origin/main at main and origin/HEAD pointing to it.
func originHeadWorld(t *testing.T) *world {
	t.Helper()
	w := featureWorld(t)
	w.Git("update-ref", "refs/remotes/origin/main", "main")
	w.Git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	return w
}

// TestBranchDefaultsToOriginHead checks that rvw branch without a base ref reviews from
// origin/HEAD's target and reports the resolved ref in the UI and the result, and that every
// spelling of the same base commit (bare, main, origin/main) shares one draft, because the key
// holds the trees only (REQ-DRF-002, Q-38).
func TestBranchDefaultsToOriginHead(t *testing.T) {
	t.Parallel()
	w := originHeadWorld(t)

	p := w.start("branch")
	if s := p.session(); !strings.Contains(s.Source, "origin/main") {
		t.Errorf("session source %q does not name origin/main", s.Source)
	}
	p.finish()
	if code := p.WaitExit(); code != 0 {
		t.Fatalf("rvw branch: exit %d, want 0; stderr:\n%s", code, p.Stderr())
	}
	if out := p.Stdout(); !strings.Contains(out, "Source: branch origin/main..HEAD") {
		t.Errorf("rvw branch: stdout does not name origin/main as the base:\n%s", out)
	}

	p = w.start("branch", "--json")
	p.finish()
	if code := p.WaitExit(); code != 0 {
		t.Fatalf("rvw branch --json: exit %d, want 0; stderr:\n%s", code, p.Stderr())
	}
	if out := p.Stdout(); !strings.Contains(out, `"branch":"origin/main"`) {
		t.Errorf("rvw branch --json: stdout does not name origin/main as the branch:\n%s", out)
	}

	// main and origin/main name the same commit, so all three spellings share one draft.
	p = w.start("branch", "main")
	p.PutSummary("from main")
	p.interrupt()
	for _, args := range [][]string{{"branch", "main"}, {"branch", "origin/main"}, {"branch"}} {
		if resumed, s := w.inspectDraft(args...); !resumed || s.Summary != "from main" {
			t.Errorf("rvw %s after rvw branch main: resumed=%v summary %q; want the draft resumed", strings.Join(args, " "), resumed, s.Summary)
		}
	}

	p = w.start("branch", "origin/main")
	p.PutSummary("kept")
	p.interrupt()
	for _, args := range [][]string{{"branch"}, {"branch", "main"}} {
		if resumed, s := w.inspectDraft(args...); !resumed || s.Summary != "kept" {
			t.Errorf("rvw %s after rvw branch origin/main: resumed=%v summary %q; want the draft resumed", strings.Join(args, " "), resumed, s.Summary)
		}
	}
}

// TestBranchDefaultsToOriginHeadWithUncommitted checks that rvw branch --uncommitted without a
// base ref reviews from the merge base with origin/HEAD's target to the uncommitted tree
// (REQ-SRC-004, Q-38). The seeded comment on a file that exists only in the worktree is the
// membership probe: a snapshot without the uncommitted changes rejects the seed.
func TestBranchDefaultsToOriginHeadWithUncommitted(t *testing.T) {
	t.Parallel()
	w := originHeadWorld(t)
	w.Write("u.txt", "only uncommitted\n")
	seed := w.SeedFile("seed.json", `{"comments":[{"target":"line","path":"u.txt","side":"new","line":1,"body":"Check this file."}]}`)

	p := w.start("branch", "--uncommitted", "--json", "--seed", seed)
	p.finish()
	p.expectExit(0)

	out := p.Stdout()
	if !strings.HasSuffix(out, "\n") {
		t.Errorf("stdout does not end with a newline: %q", out)
	}
	var got struct {
		Source struct {
			Kind        string `json:"kind"`
			Branch      string `json:"branch"`
			Uncommitted bool   `json:"uncommitted"`
		} `json:"source"`
		BaseTree string `json:"base_tree"`
		HeadTree string `json:"head_tree"`
		Summary  string `json:"summary"`
		Comments []struct {
			Author string   `json:"author"`
			Target string   `json:"target"`
			Path   string   `json:"path"`
			Side   string   `json:"side"`
			Line   int      `json:"line"`
			Code   []string `json:"code"`
			Body   string   `json:"body"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	if got.Source.Kind != "branch" || got.Source.Branch != "origin/main" || !got.Source.Uncommitted {
		t.Errorf("source %+v, want kind branch, branch origin/main, uncommitted", got.Source)
	}
	if want := w.Git("rev-parse", "main^{tree}"); got.BaseTree != want {
		t.Errorf("base_tree %s, want main's tree %s", got.BaseTree, want)
	}
	if got.HeadTree == w.Git("rev-parse", "HEAD^{tree}") {
		t.Errorf("head_tree %s is HEAD's tree; want the uncommitted tree", got.HeadTree)
	}
	if s := w.Git("show", got.HeadTree+":u.txt"); s != "only uncommitted" {
		t.Errorf("head tree u.txt %q, want the uncommitted content", s)
	}
	if s := w.Git("show", got.HeadTree+":a.go"); s != strings.TrimSpace(featureLines()) {
		t.Errorf("head tree a.go is not the committed branch content:\n%s", s)
	}
	if got.Summary != "" {
		t.Errorf("summary %q, want empty", got.Summary)
	}
	if len(got.Comments) != 1 {
		t.Fatalf("comments %+v, want the one seeded comment", got.Comments)
	}
	c := got.Comments[0]
	if c.Author != "agent" || c.Target != "line" || c.Path != "u.txt" || c.Side != "new" || c.Line != 1 ||
		len(c.Code) != 1 || c.Code[0] != "only uncommitted" || c.Body != "Check this file." {
		t.Errorf("comment %+v, want the seeded agent line comment on u.txt quoting %q", c, "only uncommitted")
	}
}

// TestBranchWithoutOriginHead checks that rvw branch without a base ref fails before serving
// when origin/HEAD is not set, and says to name a base ref.
func TestBranchWithoutOriginHead(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	p := w.run("branch")
	stderr := p.Stderr()
	if code := p.WaitExit(); code != 1 {
		t.Errorf("exit %d, want 1; stderr:\n%s", code, stderr)
	}
	for _, want := range []string{"origin/HEAD is not set", "name a base ref"} {
		if !stderrSays(stderr, want) {
			t.Errorf("stderr does not say %q:\n%s", want, stderr)
		}
	}
	if _, served := logRecord(stderr, "review started"); served {
		t.Errorf("rvw served a review:\n%s", stderr)
	}
	if out := p.Stdout(); out != "" {
		t.Errorf("stdout %q, want empty", out)
	}
}

// TestUnresolvableSource covers REQ-SRC-007.
func TestUnresolvableSource(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		setup  func(w *world)
		name   string
		reason string
		args   []string
	}{
		{
			name: "not inside a worktree", args: []string{"last"}, reason: "not inside a Git worktree",
			setup: func(w *world) {
				if err := os.RemoveAll(filepath.Join(w.Repo, ".git")); err != nil {
					w.t.Fatal(err)
				}
			},
		},
		{name: "unborn HEAD", args: []string{"last"}, reason: "HEAD is unborn", setup: func(*world) {}},
		{
			name: "no changes", args: []string{"uncommitted"}, reason: "has no changes",
			setup: func(w *world) { w.Write("a.txt", "a\n"); w.Commit("only") },
		},
		{
			name: "base ref does not resolve", args: []string{"branch", "no-such-ref"},
			reason: `base ref "no-such-ref" does not resolve to a commit`,
			setup:  func(w *world) { w.Write("a.txt", "a\n"); w.Commit("only") },
		},
		{
			name: "no merge base", args: []string{"branch", "main"}, reason: `no merge base between "main" and HEAD`,
			setup: func(w *world) {
				w.Write("a.txt", "a\n")
				w.Commit("main root")
				w.Git("checkout", "-q", "--orphan", "other")
				w.Write("b.txt", "b\n")
				w.Commit("other root")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			tc.setup(w)
			p := w.run(tc.args...)
			stderr := p.Stderr()
			if code := p.WaitExit(); code != 1 {
				t.Errorf("exit %d, want 1; stderr:\n%s", code, stderr)
			}
			if !stderrSays(stderr, tc.reason) {
				t.Errorf("stderr does not say %q:\n%s", tc.reason, stderr)
			}
			if _, served := logRecord(stderr, "review started"); served {
				t.Errorf("rvw served a review:\n%s", stderr)
			}
			if out := p.Stdout(); out != "" {
				t.Errorf("stdout %q, want empty", out)
			}
		})
	}
}

func TestSecondSignalDrainsAnalysis(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.Write("go.mod", "module example.com/p\n\ngo 1.22\n")
	w.Write("p.go", "package p\nvar X = 1\n")
	w.Commit("base")
	w.Write("p.go", "package p\nvar X = 2\n")
	scratch, marker := t.TempDir(), filepath.Join(t.TempDir(), "pid")
	w.FakeProgram("go", "#!/bin/sh\necho $$ > \"$PID_LOG\"\nexec /bin/sleep 60\n")
	w.Env = []string{"PID_LOG=" + marker, "TMPDIR=" + scratch}
	p := w.start("uncommitted")
	p.session()
	var pid int
	p.WaitFor("Go analysis started", func() bool {
		data, err := os.ReadFile(marker)
		if err != nil {
			return false
		}
		_, err = fmt.Sscan(string(data), &pid)
		return err == nil && pid > 0
	})
	p.holdShutdown()
	p.Signal(syscall.SIGINT)
	p.Signal(syscall.SIGTERM)
	if code := p.WaitExit(); code != exitSIGINT && code != exitSIGTERM {
		t.Fatalf("unexpected exit %d", code)
	}
	deadline := time.Now().Add(secondSignalLimit)
	for {
		paths, err := filepath.Glob(filepath.Join(scratch, "rvw-interfaces-*"))
		if err != nil {
			t.Fatal(err)
		}
		alive := syscall.Kill(pid, 0)
		if alive == syscall.ESRCH && len(paths) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("cleanup after forced exit: analysis process %d: %v, scratch left: %v", pid, alive, paths)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
