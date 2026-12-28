package gittest

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Shim puts a git on PATH that runs arms, the arms of a sh case over the arguments as " $* ", before the next git
// on PATH. An arm may append to $LOG, whose path Shim returns, and exec the next git itself as "$REAL_GIT".
// Shims stack. Tests that use one cannot run in parallel, because PATH is process-wide.
func Shim(t *testing.T, arms string) (log string) {
	t.Helper()
	next, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log = filepath.Join(dir, "log")
	script := "#!/bin/sh\nLOG='" + log + "'\nREAL_GIT='" + next + "'\ncase \" $* \" in\n" + arms + "\nesac\nexec \"$REAL_GIT\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o700); err != nil { //nolint:gosec // A program must be executable.
		t.Fatal(err)
	}
	// macOS checks a new program when it first runs, which on a busy machine takes longer than the time limits of
	// the commands under test.
	if err := exec.CommandContext(t.Context(), filepath.Join(dir, "git"), "--version").Run(); err != nil { //nolint:gosec // The shim.
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// LogPIDs is a Shim that logs the process ID of each command whose arguments match pattern, a sh case pattern
// over " $* ". The shim execs git, which keeps the ID, so the logged ID is git's own.
func LogPIDs(t *testing.T, pattern string) (log string) {
	t.Helper()
	return Shim(t, pattern+`) echo $$ >> "$LOG";;`)
}

func pids(t *testing.T, log string) []int {
	t.Helper()
	data, err := os.ReadFile(log) //nolint:gosec // The path is a shim's log.
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var out []int
	for field := range strings.FieldsSeq(string(data)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			t.Fatalf("PID log %s: %v", log, err)
		}
		out = append(out, pid)
	}
	return out
}

// RequireGone fails the test unless each process logged at log ends and is reaped within limit; an unreaped child
// is a zombie, which still exists. An empty log also fails the test, because the check would prove nothing.
func RequireGone(t *testing.T, log string, limit time.Duration) {
	t.Helper()
	logged := pids(t, log)
	if len(logged) == 0 {
		t.Fatal("no git process was logged; the check would prove nothing")
	}
	deadline := time.Now().Add(limit)
	for _, pid := range logged {
		for {
			err := syscall.Kill(pid, 0)
			if errors.Is(err, syscall.ESRCH) {
				break
			}
			if !time.Now().Before(deadline) {
				t.Errorf("git process %d still exists (kill 0: %v)", pid, err)
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// Gate is a Shim that can hold commands. It starts open.
type Gate struct {
	t *testing.T
	// Log lists the process ID of each command that was held: the shim's shell, which the code under test started
	// and must stop.
	Log    string
	closed string
}

// NewGate returns a gate for the commands whose arguments match pattern, as in LogPIDs.
func NewGate(t *testing.T, pattern string) *Gate {
	t.Helper()
	g := &Gate{t: t, closed: filepath.Join(t.TempDir(), "closed")}
	exists := "[ -e '" + g.closed + "' ]"
	g.Log = Shim(t, pattern+") if "+exists+`; then echo $$ >> "$LOG"; while `+exists+"; do sleep 0.05; done; fi;;")
	t.Cleanup(g.Release)
	return g
}

// Hold makes the commands that start from now on wait until Release.
func (g *Gate) Hold() {
	g.t.Helper()
	if err := os.WriteFile(g.closed, nil, 0o600); err != nil {
		g.t.Fatal(err)
	}
}

// Release lets every held command continue.
func (g *Gate) Release() {
	if err := os.Remove(g.closed); err != nil && !errors.Is(err, fs.ErrNotExist) {
		g.t.Error(err)
	}
}

// Held returns how many commands were held so far.
func (g *Gate) Held() int {
	g.t.Helper()
	return len(pids(g.t, g.Log))
}

// WaitHeld waits until n commands were held.
func (g *Gate) WaitHeld(n int) {
	g.t.Helper()
	const limit = 10 * time.Second
	for deadline := time.Now().Add(limit); g.Held() < n; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			g.t.Fatalf("the gate held %d commands within %v; want %d", g.Held(), limit, n)
		}
	}
}
