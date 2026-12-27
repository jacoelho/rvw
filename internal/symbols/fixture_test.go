package symbols_test

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/symbols"
)

func TestMain(m *testing.M) {
	if err := gittest.Setenv(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type testRepo struct {
	t   *testing.T
	dir string
}

func newTestRepo(t *testing.T) *testRepo {
	t.Helper()
	r := &testRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r *testRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *testRepo) write(path, data string) {
	r.t.Helper()
	full := filepath.Join(r.dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *testRepo) remove(path string) {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.dir, path)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *testRepo) commit(message string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", message)
}

// review is a snapshot of the repository's last commit.
type review struct {
	t    *testing.T
	snap *source.Snapshot
}

func (r *testRepo) review() *review {
	r.t.Helper()
	opened, err := source.Open(r.t.Context(), r.dir)
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() {
		if err := opened.Close(); err != nil {
			r.t.Errorf("close repo: %v", err)
		}
	})
	snap, err := opened.Resolve(r.t.Context(), slog.New(slog.DiscardHandler), source.Last())
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() {
		if err := snap.Close(); err != nil {
			r.t.Errorf("close snapshot: %v", err)
		}
	})
	return &review{t: r.t, snap: snap}
}

func (v *review) file(path string) int {
	v.t.Helper()
	for i := range v.snap.FileCount() {
		if f := v.snap.File(i); f.NewPath == path || f.NewPath == "" && f.OldPath == path {
			return i
		}
	}
	v.t.Fatalf("%s is not a changed file", path)
	return -1
}

func (v *review) changes(path string, since bool) symbols.Changes {
	v.t.Helper()
	i := v.file(path)
	d, err := v.snap.Diff(v.t.Context(), i)
	if err != nil {
		v.t.Fatal(err)
	}
	return symbols.Asker{}.Changes(v.t.Context(), v.snap, i, d, since)
}

func (v *review) definitions(path string, side source.Side, line int) symbols.Definitions {
	v.t.Helper()
	return symbols.Asker{}.Definitions(v.t.Context(), v.snap, v.file(path), side, line)
}
