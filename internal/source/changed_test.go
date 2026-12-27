package source_test

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

// TestChangedReportsWhatResolvingAgainWouldChange covers REQ-SES-010's check: each case changes the
// repository after the snapshot and expects Changed to report whether resolving the same source
// again could give other trees. No case writes an object.
func TestChangedReportsWhatResolvingAgainWouldChange(t *testing.T) {
	t.Parallel()
	uncommitted := source.Uncommitted()
	cases := []struct {
		name   string
		src    source.Source
		change func(r *repo)
		want   bool
	}{
		{"nothing", uncommitted, func(*repo) {}, false},
		{"touched, same content", uncommitted, func(r *repo) {
			later := time.Now().Add(time.Hour)
			if err := os.Chtimes(r.Path("a.txt"), later, later); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"new ignored file", uncommitted, func(r *repo) { r.Write("new.log", "ignored\n") }, false},
		{"staged, same content", uncommitted, func(r *repo) { r.Git("add", "a.txt") }, false},
		{"tracked file edited", uncommitted, func(r *repo) { r.Write("a.txt", "edited\n") }, true},
		{"staged file edited", uncommitted, func(r *repo) { r.Write("b.txt", "edited\n") }, true},
		{"untracked file deleted", uncommitted, func(r *repo) { r.Remove("untracked.txt") }, true},
		{"new untracked file", uncommitted, func(r *repo) { r.Write("another.txt", "x\n") }, true},
		{"new untracked directory", uncommitted, func(r *repo) { r.Write("dir/deep/x.txt", "x\n") }, true},
		{"commit", uncommitted, func(r *repo) { r.Commit("more") }, true},
		{"last: worktree edited", source.Last(), func(r *repo) { r.Write("a.txt", "edited\n") }, false},
		{"last: commit", source.Last(), func(r *repo) { r.Commit("more") }, true},
		{"branch: worktree edited", sourcetest.Branch(t, "main", source.HeadCommit), func(r *repo) { r.Write("a.txt", "edited\n") }, false},
		{"branch: base ref moved", sourcetest.Branch(t, "main", source.HeadCommit), func(r *repo) {
			r.Git("update-ref", "refs/heads/main", "main~1")
		}, true},
		{"branch: base ref deleted", sourcetest.Branch(t, "main", source.HeadCommit), func(r *repo) {
			r.Git("update-ref", "-d", "refs/heads/main")
		}, true},
		{"branch with uncommitted: worktree edited", sourcetest.Branch(t, "main", source.HeadUncommitted), func(r *repo) {
			r.Write("a.txt", "edited\n")
		}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := forkFixture(t).on(t)
			snap := resolve(t, r.Dir, c.src)
			c.change(r)
			objects := hashTree(t, r.Path(".git/objects"), func(string) bool { return false })
			for k := range 2 {
				got, err := snap.Changed(t.Context())
				if err != nil {
					t.Fatalf("Changed (call %d): %v", k+1, err)
				}
				if got != c.want {
					t.Fatalf("Changed (call %d) = %v; want %v", k+1, got, c.want)
				}
			}
			if after := hashTree(t, r.Path(".git/objects"), func(string) bool { return false }); !reflect.DeepEqual(after, objects) {
				t.Errorf("Changed wrote objects: %d files before, %d after", len(objects), len(after))
			}
		})
	}
}

// TestChangedReportsAMissingTrackedPathComingBack: the index still tracks the path, so resolving
// again would add it although git lists nothing untracked.
func TestChangedReportsAMissingTrackedPathComingBack(t *testing.T) {
	t.Parallel()
	writeLog := func(r *repo) { r.Write("debug.log", "back\n") }
	for _, c := range []struct {
		name  string
		track func(r *repo)
		back  func(r *repo)
	}{
		{"ignored file", func(r *repo) { r.Git("add", "-f", "debug.log") }, writeLog},
		{"ignored file added with intent to add", func(r *repo) { r.Git("add", "-f", "-N", "debug.log") }, writeLog},
		{"unmerged ignored file", func(r *repo) {
			blob := r.Git("hash-object", "-w", "debug.log")
			r.GitStdin(fmt.Sprintf("100644 %[1]s 2\tdebug.log\n100644 %[1]s 3\tdebug.log\n", blob), "update-index", "--index-info")
		}, writeLog},
		{"submodule as an empty directory", func(r *repo) {
			r.Git("update-index", "--add", "--cacheinfo", "160000,"+r.Git("rev-parse", "HEAD")+",sub")
		}, func(r *repo) {
			if err := os.MkdirAll(r.Path("sub"), 0o755); err != nil {
				r.TB.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := forkFixture(t)
			c.track(r)
			r.Remove("debug.log")
			// A second missing file that stays missing.
			r.Remove("feat.txt")
			snap := resolve(t, r.Dir, source.Uncommitted())
			for _, want := range []bool{false, true} {
				got, err := snap.Changed(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				if got != want {
					t.Fatalf("Changed = %v; want %v", got, want)
				}
				c.back(r)
			}
		})
	}
}

// TestChangedIgnoresConflictingMissingEntries: an unmerged index can hold a file and a file below
// it, which no index holds once merged.
func TestChangedIgnoresConflictingMissingEntries(t *testing.T) {
	t.Parallel()
	r := forkFixture(t)
	blob := r.Git("rev-parse", "HEAD:a.txt")
	r.GitStdin(fmt.Sprintf("100644 %[1]s 2\tdir\n100644 %[1]s 0\tdir/x\n", blob), "update-index", "--index-info")
	got, err := resolve(t, r.Dir, source.Uncommitted()).Changed(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got {
		t.Error("Changed = true with nothing changed")
	}
}

// TestChangedFailsOnceClosed: Close, or closing the repository, deletes the private index, so
// Changed fails with ErrClosed; Close of the snapshot leaves its other methods working.
func TestChangedFailsOnceClosed(t *testing.T) {
	t.Parallel()
	r := forkFixture(t)
	repo := sourcetest.Open(t, r.Dir)
	snap, err := repo.Resolve(t.Context(), quiet, source.Uncommitted())
	if err != nil {
		t.Fatal(err)
	}
	for k := range 2 {
		if err := snap.Close(); err != nil {
			t.Fatalf("Close (call %d): %v", k+1, err)
		}
	}
	if _, err := snap.Changed(t.Context()); !errors.Is(err, source.ErrClosed) {
		t.Errorf("Changed after Close: err = %v; want ErrClosed", err)
	}
	if _, err := snap.Diff(t.Context(), 0); err != nil {
		t.Errorf("Diff after the snapshot's Close: %v", err)
	}

	other, err := source.Open(t.Context(), r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := other.Resolve(t.Context(), quiet, source.Uncommitted())
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := kept.Changed(t.Context()); !errors.Is(err, source.ErrClosed) {
		t.Errorf("Changed after the repository's Close: err = %v; want ErrClosed", err)
	}
	if _, err := other.Resolve(t.Context(), quiet, source.Uncommitted()); err == nil {
		t.Error("Resolve of an uncommitted source after the repository's Close succeeded")
	}
}
