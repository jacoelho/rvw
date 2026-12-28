package source_test

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

// fuzzPaths collide on purpose: files that ignore rules match, and names used both as a file and
// as a directory.
var fuzzPaths = []string{"a.txt", "b.txt", "kept.log", "new.log", "dir", "dir/x.txt", "dir/y.log", "real/z.txt"}

var fuzzIgnores = []string{"", "*.log\n", "dir/\n", "*.log\n!kept.log\n"}

// worktreeOp is one change to the worktree alone; n picks a variant. It applies to the file only,
// or to any of fuzzPaths when only is "".
type worktreeOp struct {
	name string
	only string
	do   func(path string, n int) error
}

var worktreeOps = []worktreeOp{
	{"write", "", func(p string, n int) error { return writeFile(p, fmt.Sprintf("v%d\n", n)) }},
	{"remove", "", func(p string, _ int) error { return os.RemoveAll(p) }},
	{"make directory", "", func(p string, n int) error {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
		return writeFile(filepath.Join(p, "child.txt"), fmt.Sprintf("v%d\n", n))
	}},
	{"symlink", "", func(p string, n int) error {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
		return os.Symlink([]string{"a.txt", "real"}[n%2], p)
	}},
	{"chmod", "", func(p string, n int) error {
		info, err := os.Stat(p)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return errors.New("is a directory")
		}
		return os.Chmod(p, []fs.FileMode{0o644, 0o755}[n%2])
	}},
	{"touch", "", func(p string, n int) error {
		at := time.Now().Add(time.Duration(n+1) * time.Hour)
		return os.Chtimes(p, at, at)
	}},
	{"ignore rules", ".gitignore", func(p string, n int) error {
		return writeFile(p, fuzzIgnores[n%len(fuzzIgnores)])
	}},
}

// indexOps run only before the snapshot: a later change to the index alone is a documented miss
// of the change check (Q-57).
var indexOps = [][]string{{"add", "-A"}, {"add", "-f", "--"}, {"rm", "-r", "-q", "--cached", "--"}}

// applyFuzzOps decodes two bytes per operation, each one of worktreeOps or of the git commands
// index, applies them to r and returns their descriptions.
// An operation the worktree's state does not allow changes nothing and is described with its error.
func applyFuzzOps(r *gittest.Repo, data []byte, index [][]string) []string {
	kinds := len(worktreeOps) + len(index)
	var done []string
	for ; len(data) >= 2; data = data[2:] {
		kind, rel, n := int(data[0])%kinds, fuzzPaths[int(data[1])%len(fuzzPaths)], int(data[1])/len(fuzzPaths)%4
		var name string
		var err error
		if kind < len(worktreeOps) {
			op := worktreeOps[kind]
			if op.only != "" {
				rel = op.only
			}
			name, err = fmt.Sprintf("%s %s %d", op.name, rel, n), op.do(r.Path(rel), n)
		} else {
			args := index[kind-len(worktreeOps)]
			if args[len(args)-1] == "--" {
				args = append(slices.Clip(args), rel)
			}
			name = "git " + strings.Join(args, " ")
			_, err = r.Run(nil, "", args...)
		}
		if err != nil {
			name += " (no effect: " + strings.TrimSpace(err.Error()) + ")"
		}
		done = append(done, name)
	}
	return done
}

// FuzzChangedAgreesWithResolve covers REQ-SES-010: after any worktree changes, when Changed
// reports none, resolving the source again gives the same trees.
func FuzzChangedAgreesWithResolve(f *testing.F) {
	base := newRepo(f)
	for p, text := range map[string]string{
		"always.md": "one\n", ".gitignore": "*.log\n", "a.txt": "v0\n", "kept.log": "v0\n", "dir/x.txt": "v0\n", "dir/y.log": "v0\n", "real/z.txt": "v0\n",
	} {
		base.Write(p, text)
	}
	base.Git("add", "-A", "-f")
	base.Git("commit", "-q", "-m", "base")
	// An uncommitted edit no operation touches, so there is always something to review.
	base.Write("always.md", "two\n")

	rng := rand.New(rand.NewPCG(1, 2))
	for range 48 {
		before, after := make([]byte, 2*rng.IntN(5)), make([]byte, 2*(1+rng.IntN(4)))
		for _, b := range [][]byte{before, after} {
			for i := range b {
				b[i] = byte(rng.IntN(256))
			}
		}
		f.Add(before, after)
	}

	f.Fuzz(func(t *testing.T, before, after []byte) {
		const maxOps = 12
		if len(before) > 2*maxOps || len(after) > 2*maxOps {
			t.Skip("longer than a useful sequence")
		}
		t.Parallel()
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(dir, os.DirFS(base.Dir)); err != nil {
			t.Fatal(err)
		}
		r := &gittest.Repo{TB: t, Dir: dir}
		opened := sourcetest.Open(t, dir)

		beforeOps := applyFuzzOps(r, before, indexOps)
		snap, err := opened.Resolve(t.Context(), quiet, source.Uncommitted())
		if err != nil {
			t.Fatalf("Resolve after %q: %v", beforeOps, err)
		}
		afterOps := applyFuzzOps(r, after, nil)
		changed, err := snap.Changed(t.Context())
		if err != nil {
			t.Fatalf("Changed after %q, snapshot, %q: %v", beforeOps, afterOps, err)
		}
		if changed {
			return
		}
		again, err := opened.Resolve(t.Context(), quiet, source.Uncommitted())
		if err != nil {
			t.Fatalf("Resolve again after %q, snapshot, %q: %v", beforeOps, afterOps, err)
		}
		if again.BaseTree() != snap.BaseTree() || again.HeadTree() != snap.HeadTree() {
			t.Errorf("Changed = false after %q, snapshot, %q, but resolving again gives other trees:\n%s",
				beforeOps, afterOps, r.Git("diff-tree", "-r", "--name-status", snap.HeadTree(), again.HeadTree()))
		}
	})
}
