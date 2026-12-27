//go:build darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

type capture struct {
	job  *proc
	dir  string
	home string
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
	job := w.Launch(support.LaunchOptions{}, "/bin/sh", append([]string{"-c", script, "rvw-job", dir, rvwBin}, args...)...)
	return capture{job: &proc{Process: job, t: t}, dir: dir, home: w.Home}
}

func (c capture) attach(t *testing.T) {
	t.Helper()
	c.job.WaitFor("a private launch record", func() bool {
		data, err := os.ReadFile(filepath.Join(c.dir, "diagnostics"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		var found bool
		c.job.Address, c.job.Token, found = support.FindReview(c.home, string(data))
		return found
	})
}

func (c capture) consume(t *testing.T, want int) string {
	t.Helper()
	if got := c.job.WaitExit(); got != want {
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
	base, head := w.Git("rev-parse", "main^{tree}"), w.Git("rev-parse", "HEAD^{tree}")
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
	path := w.SeedFile("large.json", seed.String())
	for _, args := range [][]string{{"branch", "main"}, {"last"}} {
		if p := w.run(append([]string{"validate", "--seed", path}, args...)...); p.WaitExit() != 0 || p.Stdout() != "" {
			t.Fatal("validation failed")
		}
	}
	first := w.capture("branch", "main", "--seed", path)
	first.attach(t)
	second := w.capture("last", "--seed", path, "--json")
	second.attach(t)
	if first.job.Address == second.job.Address || first.job.Token == second.job.Token {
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
