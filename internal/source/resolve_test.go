package source_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

// forkFixture builds a fork-point history: main advances after feature forks, so the
// merge base differs from main's tip. HEAD is feature with staged, unstaged, untracked and
// ignored changes in the worktree.
func forkFixture(t *testing.T) *repo {
	t.Helper()
	r := newRepo(t)
	r.Write("a.txt", "a1\na2\na3\n")
	r.Write("b.txt", "b1\nb2\n")
	r.Write(".gitignore", "*.log\n")
	r.Commit("base")
	r.Git("checkout", "-q", "-b", "feature")
	r.Write("a.txt", "a1\nA2\na3\n")
	r.Write("feat.txt", "feature\n")
	r.Commit("feature 1")
	r.Write("b.txt", "b1\nB2\n")
	r.Commit("feature 2")
	r.Git("checkout", "-q", "main")
	r.Write("main-only.txt", "main\n")
	r.Commit("main advances")
	r.Git("tag", "v-main")
	r.Git("update-ref", "refs/remotes/origin/main", "main")
	r.Git("update-ref", "refs/tags/-x", "main")
	r.Git("checkout", "-q", "feature")

	r.Write("a.txt", "a1\nA2\na3\nunstaged\n")
	r.Write("b.txt", "b1\nB2\nstaged\n")
	r.Git("add", "b.txt")
	r.Write("untracked.txt", "new\n")
	r.Write("debug.log", "ignored\n")
	return r
}

// TestResolveSources checks each review source's base and head trees against a fork-point history.
func TestResolveSources(t *testing.T) {
	t.Parallel()
	r := forkFixture(t)
	head := r.Git("rev-parse", "HEAD")
	mergeBase := r.Git("merge-base", "main", "HEAD")
	forkTree := r.tree(mergeBase)
	if forkTree == r.tree("main") {
		t.Fatal("fixture: merge base tree equals main's tip, so it cannot tell them apart")
	}
	uncommitted := r.uncommittedTree(r.Dir)

	tests := []struct {
		name       string
		src        source.Source
		base, head string
	}{
		{"last", source.Last(), r.tree("HEAD^1"), r.tree("HEAD")},
		{"branch local", sourcetest.Branch(t, "main", source.HeadCommit), forkTree, r.tree("HEAD")},
		{"branch tag", sourcetest.Branch(t, "v-main", source.HeadCommit), forkTree, r.tree("HEAD")},
		{"branch remote-tracking", sourcetest.Branch(t, "origin/main", source.HeadCommit), forkTree, r.tree("HEAD")},
		{"branch commit id", sourcetest.Branch(t, r.Git("rev-parse", "main"), source.HeadCommit), forkTree, r.tree("HEAD")},
		{"branch ref starting with dash", sourcetest.Branch(t, "-x", source.HeadCommit), forkTree, r.tree("HEAD")},
		{"branch uncommitted", sourcetest.Branch(t, "main", source.HeadUncommitted), forkTree, uncommitted},
		{"uncommitted", source.Uncommitted(), r.tree("HEAD"), uncommitted},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := r.on(t)
			snap := resolve(t, r.Dir, tc.src)
			r.checkSnapshot(snap, tc.base, tc.head)
			if snap.HeadCommit() != head {
				t.Errorf("HeadCommit = %q, want %q", snap.HeadCommit(), head)
			}
		})
	}

	t.Run("uncommitted tree includes untracked and excludes ignored files", func(t *testing.T) {
		t.Parallel()
		r := r.on(t)
		paths := r.treePaths(resolve(t, r.Dir, source.Uncommitted()).HeadTree())
		if !slices.Contains(paths, "untracked.txt") {
			t.Errorf("untracked.txt missing from %v", paths)
		}
		if slices.Contains(paths, "debug.log") {
			t.Errorf("ignored debug.log present in %v", paths)
		}
	})
}

// TestResolveLastOfMergeUsesFirstParent checks that the last commit of a merge is reviewed against
// its first parent.
func TestResolveLastOfMergeUsesFirstParent(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.Write("f.txt", "1\n")
	r.Commit("root")
	r.Git("checkout", "-q", "-b", "side")
	r.Write("side.txt", "side\n")
	r.Commit("side")
	r.Git("checkout", "-q", "main")
	r.Write("main.txt", "main\n")
	r.Commit("main")
	r.Git("merge", "-q", "--no-ff", "--no-edit", "side")
	if r.tree("HEAD^1") == r.tree("HEAD^2") {
		t.Fatal("fixture: parents have the same tree")
	}
	r.checkSnapshot(resolve(t, r.Dir, source.Last()), r.tree("HEAD^1"), r.tree("HEAD"))
}

// TestResolveRootAndUnborn checks that a root commit's base is the empty tree, and an
// unborn HEAD reviews the uncommitted tree against the empty tree.
func TestResolveRootAndUnborn(t *testing.T) {
	t.Parallel()

	t.Run("root commit", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		r.Write("first.txt", "hello\n")
		r.Commit("root")
		r.checkSnapshot(resolve(t, r.Dir, source.Last()), emptyTree, r.tree("HEAD"))
	})

	t.Run("unborn uncommitted", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		r.Write("new.txt", "hello\n")
		r.Write("dir/other.txt", "x\n")
		want := r.uncommittedTree(r.Dir)
		snap := resolve(t, r.Dir, source.Uncommitted())
		r.checkSnapshot(snap, emptyTree, want)
		if snap.HeadCommit() != "" {
			t.Errorf("HeadCommit = %q, want empty for an unborn HEAD", snap.HeadCommit())
		}
	})

	t.Run("unborn needs a commit", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		r.Write("new.txt", "hello\n")
		for _, src := range []source.Source{source.Last(), sourcetest.Branch(t, "main", source.HeadCommit), sourcetest.Branch(t, "main", source.HeadUncommitted)} {
			_, err := sourcetest.Open(t, r.Dir).Resolve(t.Context(), quiet, src)
			if err == nil || !strings.Contains(err.Error(), "HEAD is unborn") {
				t.Errorf("Resolve(%s) on unborn HEAD: err = %v, want it to say HEAD is unborn", src, err)
			}
		}
	})
}

// TestResolveUnresolvable covers the unreviewable-source conditions the source package detects:
// each fails with a message naming its reason (REQ-SRC-007).
func TestResolveUnresolvable(t *testing.T) {
	t.Parallel()
	r := forkFixture(t)
	orphan := newRepo(t)
	orphan.Write("a.txt", "a\n")
	orphan.Commit("main root")
	orphan.Git("checkout", "-q", "--orphan", "other")
	orphan.Write("b.txt", "b\n")
	orphan.Commit("other root")
	clean := newRepo(t)
	clean.Write("a.txt", "a\n")
	clean.Commit("only")

	tests := []struct {
		name   string
		dir    string
		reason string
		src    source.Source
	}{
		{"--help is a ref that does not resolve", r.Dir, `base ref "--help" does not resolve to a commit`, sourcetest.Branch(t, "--help", source.HeadCommit)},
		{"unknown base ref", r.Dir, `base ref "no-such-ref" does not resolve to a commit`, sourcetest.Branch(t, "no-such-ref", source.HeadUncommitted)},
		{"no merge base", orphan.Dir, `no merge base between "main" and HEAD`, sourcetest.Branch(t, "main", source.HeadCommit)},
		{"nothing to review", clean.Dir, "nothing to review: uncommitted changes has no changes", source.Uncommitted()},
		{"empty branch", clean.Dir, "nothing to review: branch main..HEAD has no changes", sourcetest.Branch(t, "main", source.HeadCommit)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			snap, err := sourcetest.Open(t, tc.dir).Resolve(t.Context(), quiet, tc.src)
			if err == nil || err.Error() != tc.reason {
				t.Fatalf("Resolve(%s) = %v, %v; want error %q", tc.src, snap, err, tc.reason)
			}
		})
	}

	t.Run("not inside a worktree", func(t *testing.T) {
		t.Parallel()
		repo, err := source.Open(t.Context(), t.TempDir())
		if repo != nil {
			_ = repo.Close()
		}
		if err == nil || err.Error() != "not inside a Git worktree" {
			t.Fatalf("Open outside a worktree: err = %v, want not inside a Git worktree", err)
		}
	})
}

// TestOriginHeadResolves checks origin/HEAD's target as the base ref: OriginHead names it, and
// Resolve of a branch source on that name reviews from the merge base with it.
func TestOriginHeadResolves(t *testing.T) {
	t.Parallel()
	setOriginHead := func(r *repo, target string) { r.Git("symbolic-ref", "refs/remotes/origin/HEAD", target) }

	t.Run("symbolic to a remote-tracking branch", func(t *testing.T) {
		t.Parallel()
		r := forkFixture(t)
		setOriginHead(r, "refs/remotes/origin/main")
		for _, head := range []source.Head{source.HeadCommit, source.HeadUncommitted} {
			repo := sourcetest.Open(t, r.Dir)
			ref, err := repo.OriginHead(t.Context())
			if err != nil {
				t.Fatalf("OriginHead: %v", err)
			}
			snap := resolve(t, r.Dir, sourcetest.Branch(t, ref, head))
			want := resolve(t, r.Dir, sourcetest.Branch(t, "origin/main", head))
			if snap.BaseTree() != want.BaseTree() || snap.HeadTree() != want.HeadTree() {
				t.Errorf("head %v: trees %s..%s; want those of origin/main, %s..%s",
					head, snap.BaseTree(), snap.HeadTree(), want.BaseTree(), want.HeadTree())
			}
			if got := snap.Source().BaseRef(); got != "origin/main" {
				t.Errorf("head %v: BaseRef = %q, want origin/main", head, got)
			}
		}
	})

	t.Run("not set", func(t *testing.T) {
		t.Parallel()
		missing := forkFixture(t)
		nonSymbolic := forkFixture(t)
		nonSymbolic.Git("update-ref", "refs/remotes/origin/HEAD", "main")
		for name, r := range map[string]*repo{"missing": missing, "not symbolic": nonSymbolic} {
			if ref, err := sourcetest.Open(t, r.Dir).OriginHead(t.Context()); !errors.Is(err, source.ErrOriginHeadUnset) {
				t.Errorf("%s: OriginHead = %q, %v; want ErrOriginHeadUnset", name, ref, err)
			}
		}
	})

	t.Run("local branch shares the short name", func(t *testing.T) {
		t.Parallel()
		r := forkFixture(t)
		setOriginHead(r, "refs/remotes/origin/main")
		r.Git("branch", "origin/main", "HEAD~1")
		remoteBase := r.tree(r.Git("merge-base", "refs/remotes/origin/main", "HEAD"))
		if remoteBase == r.tree(r.Git("merge-base", "refs/heads/origin/main", "HEAD")) {
			t.Fatal("fixture: the local and remote-tracking branches give the same base")
		}
		ref, err := sourcetest.Open(t, r.Dir).OriginHead(t.Context())
		if err != nil {
			t.Fatalf("OriginHead: %v", err)
		}
		if snap := resolve(t, r.Dir, sourcetest.Branch(t, ref, source.HeadCommit)); snap.BaseTree() != remoteBase {
			t.Errorf("OriginHead = %q resolves to base %s; want the remote-tracking branch's %s", ref, snap.BaseTree(), remoteBase)
		}
	})

	t.Run("dangling", func(t *testing.T) {
		t.Parallel()
		r := forkFixture(t)
		setOriginHead(r, "refs/remotes/origin/gone")
		repo := sourcetest.Open(t, r.Dir)
		ref, err := repo.OriginHead(t.Context())
		if err != nil {
			t.Fatalf("OriginHead: %v", err)
		}
		_, err = repo.Resolve(t.Context(), quiet, sourcetest.Branch(t, ref, source.HeadCommit))
		if err == nil || !strings.Contains(err.Error(), `base ref "origin/gone" does not resolve`) ||
			strings.Contains(err.Error(), source.ErrOriginHeadUnset.Error()) {
			t.Errorf("Resolve(%q) err = %v; want the base ref not to resolve", ref, err)
		}
	})

	t.Run("at the current commit", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		r.Write("a.txt", "a\n")
		r.Commit("only")
		r.Git("update-ref", "refs/remotes/origin/main", "HEAD")
		setOriginHead(r, "refs/remotes/origin/main")
		repo := sourcetest.Open(t, r.Dir)
		ref, err := repo.OriginHead(t.Context())
		if err != nil {
			t.Fatalf("OriginHead: %v", err)
		}
		_, err = repo.Resolve(t.Context(), quiet, sourcetest.Branch(t, ref, source.HeadCommit))
		if want := "nothing to review: branch origin/main..HEAD has no changes"; err == nil || err.Error() != want {
			t.Errorf("Resolve(%q) err = %v; want %q", ref, err, want)
		}
	})

	t.Run("unborn HEAD", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		r.Write("new.txt", "hello\n")
		commit := r.Git("commit-tree", emptyTree, "-m", "remote")
		r.Git("update-ref", "refs/remotes/origin/main", commit)
		setOriginHead(r, "refs/remotes/origin/main")
		repo := sourcetest.Open(t, r.Dir)
		ref, err := repo.OriginHead(t.Context())
		if err != nil {
			t.Fatalf("OriginHead: %v", err)
		}
		_, err = repo.Resolve(t.Context(), quiet, sourcetest.Branch(t, ref, source.HeadUncommitted))
		if err == nil || !strings.Contains(err.Error(), "HEAD is unborn") {
			t.Errorf("Resolve(%q) on unborn HEAD: err = %v, want it to say HEAD is unborn", ref, err)
		}
	})

	t.Run("cancelled", func(t *testing.T) {
		t.Parallel()
		r := forkFixture(t)
		setOriginHead(r, "refs/remotes/origin/main")
		repo := sourcetest.Open(t, r.Dir)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		ref, err := repo.OriginHead(ctx)
		if !errors.Is(err, context.Canceled) || errors.Is(err, source.ErrOriginHeadUnset) {
			t.Errorf("OriginHead with a cancelled context = %q, %v; want context.Canceled", ref, err)
		}
	})
}

// TestResolveFromLinkedWorktreeAndSubdirectory checks that the worktree containing the start
// directory is reviewed, whole, whichever directory rvw starts in.
func TestResolveFromLinkedWorktreeAndSubdirectory(t *testing.T) {
	t.Parallel()
	r := forkFixture(t)
	r.Write("sub/dir/inner.txt", "inner\n")
	r.Commit("subdirectory")
	r.Write("top.txt", "top-level change\n")
	r.Write("sub/dir/inner.txt", "inner changed\n")

	t.Run("subdirectory", func(t *testing.T) {
		t.Parallel()
		r := r.on(t)
		want := r.uncommittedTree(r.Dir)
		for _, src := range []source.Source{source.Uncommitted(), sourcetest.Branch(t, "main", source.HeadUncommitted), source.Last()} {
			fromRoot := resolve(t, r.Dir, src)
			fromSub := resolve(t, r.Path("sub/dir"), src)
			if fromSub.BaseTree() != fromRoot.BaseTree() || fromSub.HeadTree() != fromRoot.HeadTree() {
				t.Errorf("%s: subdirectory trees %s..%s, root %s..%s", src,
					fromSub.BaseTree(), fromSub.HeadTree(), fromRoot.BaseTree(), fromRoot.HeadTree())
			}
			if got, want := snapshotChanges(fromSub), snapshotChanges(fromRoot); !slices.Equal(got, want) {
				t.Errorf("%s: subdirectory files %v, root %v", src, got, want)
			}
		}
		snap := resolve(t, r.Path("sub/dir"), source.Uncommitted())
		r.checkSnapshot(snap, r.tree("HEAD"), want)
		if !slices.Contains(r.treePaths(snap.HeadTree()), "top.txt") {
			t.Error("a change outside the start directory is missing from the uncommitted tree")
		}
	})

	t.Run("linked worktree", func(t *testing.T) {
		t.Parallel()
		r := r.on(t)
		wt := r.Path("../linked")
		r.Git("worktree", "add", "-q", "-b", "linked", wt, "feature")
		if err := writeFile(wt+"/a.txt", "linked change\n"); err != nil {
			t.Fatal(err)
		}
		if err := writeFile(wt+"/deep/new.txt", "linked untracked\n"); err != nil {
			t.Fatal(err)
		}
		repo := sourcetest.Open(t, wt+"/deep")
		snap, err := repo.Resolve(t.Context(), quiet, source.Uncommitted())
		if err != nil {
			t.Fatal(err)
		}
		if snap.TopLevel() != wt {
			t.Errorf("TopLevel = %q, want %q", snap.TopLevel(), wt)
		}
		r.checkSnapshot(snap, r.tree("linked"), r.uncommittedTree(wt))
		if got := snapshotChanges(snap); len(got) != 2 {
			t.Errorf("linked worktree changes = %v, want a.txt and deep/new.txt only", got)
		}
	})
}

// TestUncommittedSeesSameSizeEdit covers the uncommitted tree against Git's racy-clean case: a
// tracked file rewritten with the same size and the same mtime second as its index entry, where
// that second is also the index file's own mtime. git status reports the edit; the uncommitted
// tree must contain it. core.trustctime=false keeps the fixture independent of ctime, which a
// test cannot set.
func TestUncommittedSeesSameSizeEdit(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.Git("config", "core.trustctime", "false")
	t0 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	r.Write("f.txt", "one\ntwo\n")
	setMtime(t, r.Path("f.txt"), t0)
	r.Commit("base")
	r.Write("f.txt", "one\nTWO\n")
	setMtime(t, r.Path("f.txt"), t0)
	setMtime(t, r.Path(".git/index"), t0)
	if st := string(r.Raw([]string{"GIT_OPTIONAL_LOCKS=0"}, "status", "--porcelain")); st != " M f.txt\n" {
		t.Fatalf("fixture: git status = %q, want the edit reported", st)
	}
	want := r.uncommittedTree(r.Dir)
	if want == r.tree("HEAD") {
		t.Fatal("fixture: oracle tree equals HEAD")
	}
	snap, err := sourcetest.Open(t, r.Dir).Resolve(t.Context(), quiet, source.Uncommitted())
	if err != nil {
		t.Fatalf("Resolve(uncommitted) = %v; git status reports f.txt modified", err)
	}
	r.checkSnapshot(snap, r.tree("HEAD"), want)
}

func setMtime(t *testing.T, p string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}
