//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

type capture struct {
	job *proc
	dir string
}

func (w *world) capture(args ...string) capture {
	t := w.t
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const script = `set -e
run=$1
shift
umask 077
exec "$@" >"$run/result" 2>"$run/diagnostics"`
	cmd := exec.CommandContext(t.Context(), "/bin/sh", append([]string{"-c", script, "rvw-job", dir, rvwBin}, args...)...)
	cmd.Dir = w.repo
	cmd.Env = w.env()
	p := &proc{t: t, home: w.home, cmd: cmd, done: make(chan struct{})}
	p.start()
	return capture{job: p, dir: dir}
}

func (c capture) attach(t *testing.T) {
	t.Helper()
	deadline := time.After(waitLimit)
	for {
		data, err := os.ReadFile(filepath.Join(c.dir, "diagnostics"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if addr, token, found := support.FindReview(c.job.home, string(data)); found {
			c.job.addr, c.job.token = addr, token
			return
		}
		select {
		case <-c.job.done:
			t.Fatal("owner exited before attachment")
		case <-t.Context().Done():
			t.Fatal("trial cancelled")
		case <-deadline:
			t.Fatal("no private launch record")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (c capture) consume(t *testing.T, want int) string {
	t.Helper()
	select {
	case <-c.job.done:
	case <-time.After(waitLimit):
		t.Fatal("job did not terminate")
	}
	if got := c.job.cmd.ProcessState.ExitCode(); got != want {
		t.Fatalf("status %d, want %d", got, want)
	}
	for _, name := range []string{"result", "diagnostics"} {
		info, err := os.Stat(filepath.Join(c.dir, name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s is not private", name)
		}
		if name == "result" && want != 0 && info.Size() != 0 {
			t.Fatal("unexpected failed output")
		}
	}
	if want != 0 {
		return ""
	}
	return readFile(t, filepath.Join(c.dir, "result"))
}

func TestPrivateHandoff(t *testing.T) {
	w := featureWorld(t)
	base, head := w.git("rev-parse", "main^{tree}"), w.git("rev-parse", "HEAD^{tree}")
	var seed, md, result strings.Builder
	fmt.Fprintf(&md, "# Review\n\nSource: branch main..HEAD (base %.7s, head %.7s)\n\n## Comments\n\n### Review\n", base, head)
	fmt.Fprintf(&result, `{"source":{"kind":"last","uncommitted":false},"base_tree":"%s","head_tree":"%s","summary":"","comments":[`, base, head)
	seed.WriteString(`{"comments":[`)
	for i := range 64 {
		body := fmt.Sprintf("entry-%02d-%s", i, strings.Repeat("x", 60000))
		if i > 0 {
			seed.WriteByte(',')
			result.WriteByte(',')
		}
		fmt.Fprintf(&seed, `{"target":"review","body":"%s"}`, body)
		fmt.Fprintf(&result, `{"author":"agent","target":"review","body":"%s"}`, body)
		fmt.Fprintf(&md, "\n(agent)\n> %s\n", body)
	}
	seed.WriteString("]}")
	result.WriteString("]}\n")
	path := w.seedFile("large.json", seed.String())
	for _, args := range [][]string{{"branch", "main"}, {"last"}} {
		if p := w.run(append([]string{"validate", "--seed", path}, args...)...); p.exitCode() != 0 || p.stdout.String() != "" {
			t.Fatal("validation failed")
		}
	}
	first := w.capture("branch", "main", "--seed", path)
	first.attach(t)
	second := w.capture("last", "--seed", path, "--json")
	second.attach(t)
	if first.job.addr == second.job.addr || first.job.token == second.job.token {
		t.Fatal("jobs shared a session")
	}
	conflict := w.capture("branch", "main")
	conflict.consume(t, 1)
	if !first.job.finish().Delivered || !second.job.finish().Delivered {
		t.Fatal("finish failed")
	}
	for _, tc := range []struct {
		run  capture
		want string
	}{{first, md.String()}, {second, result.String()}} {
		got := tc.run.consume(t, 0)
		if got != tc.want {
			t.Fatalf("result differed, %d bytes, expected %d", len(got), len(tc.want))
		}
		t.Logf("verified %d bytes", len(got))
	}
}
