//go:build darwin

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

// rvwBin is the rvw binary under test, which TestMain builds.
var rvwBin string

// waitLimit bounds every wait on a child process or its output.
const waitLimit = 30 * time.Second

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "rvw-process-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	rvwBin = filepath.Join(dir, "rvw")
	build := exec.CommandContext(context.Background(), "go", "build", "-o", rvwBin, ".")
	build.Stdout, build.Stderr = os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "build rvw:", err)
		return 1
	}
	return m.Run()
}

// world is a support.World whose processes run the rvw that TestMain builds.
type world struct {
	*support.World
	t *testing.T
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return &world{World: support.NewWorld(t), t: t}
}

// drafts lists the saved drafts.
func (w *world) drafts() []string {
	w.t.Helper()
	paths, err := filepath.Glob(filepath.Join(w.draftDir(), "*.json"))
	if err != nil {
		w.t.Fatal(err)
	}
	return paths
}

// draft returns the path of the only saved draft.
func (w *world) draft() string {
	w.t.Helper()
	drafts := w.drafts()
	if len(drafts) != 1 {
		w.t.Fatalf("drafts %v, want exactly one", drafts)
	}
	return drafts[0]
}

func (w *world) draftDir() string { return w.stateDir("drafts") }

// stateDir is a directory rvw keeps under HOME, such as drafts or ledgers.
func (w *world) stateDir(name string) string {
	return filepath.Join(w.Home, "Library", "Application Support", "rvw", name)
}

// proc is one running rvw.
type proc struct {
	*support.Process
	t *testing.T
}

func (w *world) launch(stdout io.Writer, args ...string) *proc {
	w.t.Helper()
	return &proc{Process: w.Launch(support.LaunchOptions{Stdout: stdout}, rvwBin, args...), t: w.t}
}

// start starts rvw and waits until it serves the review.
func (w *world) start(args ...string) *proc {
	w.t.Helper()
	return w.startTo(nil, args...)
}

// startTo is start with stdout as rvw's standard output.
func (w *world) startTo(stdout io.Writer, args ...string) *proc {
	w.t.Helper()
	p := w.launch(stdout, args...)
	p.WaitServing()
	return p
}

// run starts rvw and waits for it to exit, for invocations that never serve.
func (w *world) run(args ...string) *proc {
	w.t.Helper()
	p := w.launch(nil, args...)
	p.WaitExit()
	return p
}

// expectExit waits until rvw exits and fails the test unless its status is want.
func (p *proc) expectExit(want int) {
	p.t.Helper()
	if code := p.WaitExit(); code != want {
		p.t.Fatalf("exit %d, want %d; stderr:\n%s", code, want, p.Stderr())
	}
}

// interrupt ends the review with SIGINT, which keeps its draft.
func (p *proc) interrupt() {
	p.t.Helper()
	p.Signal(syscall.SIGINT)
	p.expectExit(exitSIGINT)
}

// holdShutdown opens a connection that sends the complete headers of an authorised PUT
// /api/summary with Expect: 100-continue but never its body, and returns once the server has
// answered 100 Continue. net/http sends that only on the handler's first body read, which follows
// the token, Origin and Content-Type checks, so on return the handler is running and blocked on the
// body: the connection is active and the server's Shutdown waits its full timeout before rvw can
// report an outcome.
func (p *proc) holdShutdown() {
	p.t.Helper()
	var d net.Dialer
	conn, err := d.DialContext(p.t.Context(), "tcp", p.Address)
	if err != nil {
		p.t.Fatal(err)
	}
	p.t.Cleanup(func() { _ = conn.Close() })
	head := "PUT /api/summary HTTP/1.1\r\n" +
		"Host: " + p.Address + "\r\n" +
		"Authorization: Bearer " + p.Token + "\r\n" +
		"Origin: http://" + p.Address + "\r\n" +
		"Rvw-Generation: 1\r\n" +
		"Content-Type: application/json\r\n" +
		"Expect: 100-continue\r\n" +
		"Content-Length: 100\r\n\r\n"
	if _, err := io.WriteString(conn, head); err != nil {
		p.t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(waitLimit)); err != nil {
		p.t.Fatal(err)
	}
	// A refused request (401, 403, 415) gets a final status and no 100.
	rd := bufio.NewReader(conn)
	status, err := rd.ReadString('\n')
	if err != nil {
		p.t.Fatalf("holdShutdown: reading the interim response: %v (read %q)", err, status)
	}
	if got := strings.TrimRight(status, "\r\n"); got != "HTTP/1.1 100 Continue" {
		p.t.Fatalf("holdShutdown: status line %q, want HTTP/1.1 100 Continue", got)
	}
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			p.t.Fatalf("holdShutdown: reading the interim response: %v", err)
		}
		if line == "\r\n" {
			break
		}
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		p.t.Fatal(err)
	}
}

// signalTwice sends SIGINT, checks that rvw is still running a moment later, then sends then
// every 50 ms until rvw exits. It fails the test unless rvw exits with want within limit of the
// first signal.
func (p *proc) signalTwice(scenario string, then syscall.Signal, want int, limit time.Duration) {
	p.t.Helper()
	start := time.Now()
	p.Signal(syscall.SIGINT)
	time.Sleep(300 * time.Millisecond)
	if !p.Running() {
		p.t.Fatalf("%s: rvw exited %d within %v of the first signal, before the second; stderr:\n%s",
			scenario, p.WaitExit(), time.Since(start), p.Stderr())
	}
	p.WaitFor(scenario+": rvw exited", func() bool {
		p.Signal(then)
		time.Sleep(50 * time.Millisecond)
		return !p.Running()
	})
	if code, elapsed := p.WaitExit(), time.Since(start); code != want || elapsed >= limit {
		p.t.Fatalf("%s: exit %d after %v; want %d within %v; stderr:\n%s", scenario, code, elapsed, want, limit, p.Stderr())
	}
}

type sessionView struct {
	Viewed   []int  `json:"viewed"`
	Source   string `json:"source"`
	Summary  string `json:"summary"`
	Comments []struct {
		ID     string `json:"id"`
		Author string `json:"author"`
		Body   string `json:"body"`
	} `json:"comments"`
}

func (p *proc) session() sessionView {
	p.t.Helper()
	var s sessionView
	p.Get("/api/session", &s)
	return s
}

const resumedNotice = "resuming the saved draft"

// logRecords parses rvw's stderr records, slog text lines of key=value pairs whose values are
// bare or Go-quoted, into their attributes by key. Lines that are not records, such as usage
// help, are skipped.
func logRecords(stderr string) []map[string]string {
	var out []map[string]string
	for line := range strings.Lines(stderr) {
		rec := map[string]string{}
		rest := strings.TrimSpace(line)
		for rest != "" {
			key, after, ok := strings.Cut(rest, "=")
			if !ok || key == "" || strings.ContainsAny(key, " \"") {
				break
			}
			var v string
			if strings.HasPrefix(after, `"`) {
				q, err := strconv.QuotedPrefix(after)
				if err != nil {
					break
				}
				v, _ = strconv.Unquote(q)
				after = after[len(q):]
			} else {
				v, after, _ = strings.Cut(after, " ")
			}
			rec[key] = v
			rest = strings.TrimLeft(after, " ")
		}
		if _, ok := rec["msg"]; ok {
			out = append(out, rec)
		}
	}
	return out
}

// logRecord returns the first stderr record with message msg.
func logRecord(stderr, msg string) (map[string]string, bool) {
	for _, r := range logRecords(stderr) {
		if r["msg"] == msg {
			return r, true
		}
	}
	return nil, false
}

// countRecords counts the stderr records with message msg.
func countRecords(stderr, msg string) int {
	n := 0
	for _, r := range logRecords(stderr) {
		if r["msg"] == msg {
			n++
		}
	}
	return n
}

// stderrSays reports whether stderr holds s in plain text or in one record's value.
func stderrSays(stderr, s string) bool {
	if strings.Contains(stderr, s) {
		return true
	}
	for _, r := range logRecords(stderr) {
		for _, v := range r {
			if strings.Contains(v, s) {
				return true
			}
		}
	}
	return false
}

// inspectDraft reruns rvw with args, reports whether it resumed a draft and what the session
// holds, and interrupts it again (which keeps any draft as it was).
func (w *world) inspectDraft(args ...string) (resumed bool, s sessionView) {
	w.t.Helper()
	p := w.start(args...)
	s = p.session()
	p.interrupt()
	_, resumed = logRecord(p.Stderr(), resumedNotice)
	return resumed, s
}
