//go:build darwin

package support

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// waitLimit bounds every wait on a child process and every request.
const waitLimit = 30 * time.Second

// Process is one running rvw that serves a review.
type Process struct {
	t      *testing.T
	cmd    *exec.Cmd
	client *http.Client
	home   string
	stdout *output
	stderr *output
	done   chan struct{}
	// Address is the host and port rvw listens on.
	Address string
	// Token is the session token requests carry.
	Token string
}

var (
	startedID = regexp.MustCompile(`msg="review started" id=(\S+)`)
	reviewURL = regexp.MustCompile(`^http://(127\.0\.0\.1:\d+)/#token=(\S+)$`)
)

// FindReview returns where the rvw that wrote stderr serves its review: the running record under home of the
// review ID that rvw names. It is false until rvw serves, and after it ended.
func FindReview(home, stderr string) (address, token string, found bool) {
	started := startedID.FindStringSubmatch(stderr)
	if started == nil {
		return "", "", false
	}
	records, err := filepath.Glob(filepath.Join(home, "Library", "Application Support", "rvw", "drafts", "*.lock"))
	if err != nil {
		return "", "", false
	}
	for _, path := range records {
		data, err := os.ReadFile(path) //nolint:gosec // The path is in the test's own home.
		if err != nil {
			continue
		}
		var running struct {
			ID  string `json:"id"`
			URL string `json:"url"`
		}
		if json.Unmarshal(data, &running) != nil || running.ID != started[1] {
			continue
		}
		if at := reviewURL.FindStringSubmatch(running.URL); at != nil {
			return at[1], at[2], true
		}
	}
	return "", "", false
}

// LaunchOptions describe how a program starts.
type LaunchOptions struct {
	// Stdout is the program's standard output; nil collects it for Process.Stdout.
	Stdout io.Writer
	// Dir is the working directory; empty is the world's repository.
	Dir string
}

// Start runs binary in the world's repository and waits until it serves the review.
func (w *World) Start(binary string, args ...string) *Process {
	w.t.Helper()
	return w.StartIn(w.Repo, binary, args...)
}

// StartIn is Start in another directory, such as a linked worktree.
func (w *World) StartIn(dir, binary string, args ...string) *Process {
	w.t.Helper()
	p := w.Launch(LaunchOptions{Dir: dir}, binary, args...)
	p.WaitServing()
	return p
}

// StartWithPipe is Start with a pipe as the process's standard output, as an agent reads it. The caller
// closes the reader, and Process.Stdout stays empty.
func (w *World) StartWithPipe(binary string, args ...string) (*Process, *PipeReader) {
	w.t.Helper()
	path := filepath.Join(w.t.TempDir(), "stdout")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		w.t.Fatal(err)
	}
	// A FIFO opens for writing only once it has a reader, and for reading without a writer only when nonblocking.
	read, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0) //nolint:gosec // The path is in the test's own directory.
	if err != nil {
		w.t.Fatal(err)
	}
	write, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // The path is in the test's own directory.
	if err != nil {
		w.t.Fatal(err)
	}
	p := w.Launch(LaunchOptions{Stdout: write}, binary, args...)
	if err := write.Close(); err != nil {
		w.t.Fatal(err)
	}
	p.WaitServing()
	return p, &PipeReader{file: read}
}

// PipeReader is the reading end of a process's standard output.
type PipeReader struct{ file *os.File }

// Close closes the reading end and waits until no process holds it. A child that another test starts holds a
// copy until it runs its program, and a write to the pipe succeeds until then.
func (r *PipeReader) Close() error {
	if err := r.file.Close(); err != nil {
		return err
	}
	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		probe, err := os.OpenFile(r.file.Name(), os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if errors.Is(err, syscall.ENXIO) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := probe.Close(); err != nil {
			return err
		}
	}
	return fmt.Errorf("another process still reads %s", r.file.Name())
}

// Launch starts binary as an agent runs it: in a session of its own, without a terminal. A process still
// running when the test ends is interrupted, then killed.
func (w *World) Launch(options LaunchOptions, binary string, args ...string) *Process {
	w.t.Helper()
	p := &Process{
		t: w.t, home: w.Home, stdout: &output{}, stderr: &output{}, done: make(chan struct{}),
		client: &http.Client{Timeout: waitLimit, Transport: &http.Transport{}},
	}
	p.cmd = exec.CommandContext(w.t.Context(), binary, args...) //nolint:gosec // The tests build the binary and name the arguments.
	p.cmd.Dir, p.cmd.Env, p.cmd.Stdout, p.cmd.Stderr = cmp.Or(options.Dir, w.Repo), w.environment(), options.Stdout, p.stderr
	if options.Stdout == nil {
		p.cmd.Stdout = p.stdout
	}
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	p.cmd.Cancel = func() error { return p.cmd.Process.Signal(os.Interrupt) }
	p.cmd.WaitDelay = waitLimit
	if err := p.cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	go func() {
		defer close(p.done)
		if err := p.cmd.Wait(); err != nil {
			p.stderr.note("rvw ended: " + err.Error())
		}
	}()
	w.t.Cleanup(func() {
		p.client.CloseIdleConnections()
		<-p.done
	})
	return p
}

// WaitServing waits until the process serves its review.
func (p *Process) WaitServing() {
	p.t.Helper()
	p.WaitFor("it served the review", func() bool {
		var found bool
		p.Address, p.Token, found = FindReview(p.home, p.stderr.String())
		return found
	})
}

// WaitFor waits until condition holds. It fails the test after 30 s, or when the process has ended without it.
func (p *Process) WaitFor(what string, condition func() bool) {
	p.t.Helper()
	deadline := time.NewTimer(waitLimit)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		ended := !p.Running()
		if condition() {
			return
		}
		if ended {
			p.t.Fatalf("rvw ended before %s; stderr:\n%s", what, p.stderr)
		}
		select {
		case <-p.done:
		case <-deadline.C:
			p.t.Fatalf("%v passed before %s; stderr:\n%s", waitLimit, what, p.stderr)
		case <-tick.C:
		}
	}
}

// WaitExit waits for the process to end and returns its exit status.
func (p *Process) WaitExit() int {
	p.t.Helper()
	select {
	case <-p.done:
	case <-time.After(waitLimit):
		p.t.Fatalf("rvw did not end within %v; stderr:\n%s", waitLimit, p.stderr)
	}
	return p.cmd.ProcessState.ExitCode()
}

// Running reports whether the process has not ended.
func (p *Process) Running() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

// Stdout returns what the process has written to its standard output.
func (p *Process) Stdout() string { return p.stdout.String() }

// Stderr returns what the process has written to its standard error, followed by how it ended when that
// was a failure.
func (p *Process) Stderr() string { return p.stderr.String() }

// Request is one HTTP request to a running rvw.
type Request struct {
	// Header replaces the headers Do sends by default; a name with no values removes one.
	Header http.Header
	Method string
	// Path is the path with its query.
	Path string
	Body string
}

// Reply is what rvw answered.
type Reply struct {
	Header http.Header
	Body   string
	Status int
}

// Do sends a request for the first generation of the review: with the session token, the
// generation header, the review's own Origin on a request that can change state, and a
// JSON content type on a request with a body.
func (p *Process) Do(request Request) Reply {
	p.t.Helper()
	req, err := http.NewRequestWithContext(p.t.Context(), request.Method, "http://"+p.Address+request.Path, strings.NewReader(request.Body))
	if err != nil {
		p.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.Token)
	req.Header.Set("Rvw-Generation", "1")
	if request.Method != http.MethodGet {
		req.Header.Set("Origin", "http://"+p.Address)
	}
	if request.Body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	maps.Copy(req.Header, request.Header)
	resp, err := p.client.Do(req)
	if err != nil {
		p.t.Fatalf("%s %s: %v; stderr:\n%s", request.Method, request.Path, err, p.stderr)
	}
	body, err := io.ReadAll(resp.Body)
	if closeErr := resp.Body.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		p.t.Fatalf("%s %s: read the reply: %v", request.Method, request.Path, err)
	}
	return Reply{Header: resp.Header, Body: string(body), Status: resp.StatusCode}
}

// Must sends a request as Do does, fails the test unless rvw answers with status want, and returns the body.
func (p *Process) Must(method, path, body string, want int) string {
	p.t.Helper()
	reply := p.Do(Request{Method: method, Path: path, Body: body})
	if reply.Status != want {
		p.t.Fatalf("%s %s: status %d, want %d; body %s", method, path, reply.Status, want, reply.Body)
	}
	return reply.Body
}

// Get decodes the JSON document at path into out.
func (p *Process) Get(path string, out any) {
	p.t.Helper()
	body := p.Must(http.MethodGet, path, "", http.StatusOK)
	if err := json.Unmarshal([]byte(body), out); err != nil {
		p.t.Fatalf("GET %s: %v; body %s", path, err, body)
	}
}

// output collects what a process writes while the test reads it.
type output struct {
	buffer bytes.Buffer
	mu     sync.Mutex
}

// Write appends data.
func (o *output) Write(data []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buffer.Write(data)
}

func (o *output) note(line string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.buffer.WriteString(line + "\n")
}

// String returns everything written so far.
func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buffer.String()
}

// Signal sends the process a signal, which does nothing once the process has ended.
func (p *Process) Signal(signal os.Signal) {
	p.t.Helper()
	if err := p.cmd.Process.Signal(signal); err != nil && !errors.Is(err, os.ErrProcessDone) {
		p.t.Fatal(err)
	}
}
