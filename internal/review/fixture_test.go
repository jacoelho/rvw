package review_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

// Fixture paths. The last commit modifies a.go and b.go, deletes del.go, renames old.go to
// ren.go, and adds add.go, long.go, bin.dat, a path with a tab and a path that is not UTF-8.
const (
	pathA       = "a.go"
	pathB       = "b.go"
	pathAdded   = "add.go"
	pathDeleted = "del.go"
	pathRenOld  = "old.go"
	pathRenNew  = "ren.go"
	pathLong    = "long.go"
	pathBinary  = "bin.dat"
	pathTab     = "tab\tname.go"
	pathNonUTF8 = "\xff.go"
)

func numbered(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s %d", prefix, i+1)
	}
	return out
}

var (
	aOld   = numbered("a", 10)
	aNew   = slices.Concat(aOld[:1], []string{"a 2 changed"}, aOld[2:])
	bOld   = numbered("b", 10)
	bNew   = slices.Concat(bOld[:3], []string{"b 4 changed", "b 5 changed"}, bOld[5:])
	delOld = numbered("deleted", 3)
	renOld = numbered("renamed file line", 10)
	// added holds the quoting cases: é straddles byte 500 of line 2, and lines 3 and 4 sit at and
	// past the quote line limit.
	added = []string{
		"short", strings.Repeat("a", 499) + "é" + "tail", strings.Repeat("b", 500), strings.Repeat("c", 501),
	}
	longNew = numbered("long", 30)
)

func TestMain(m *testing.M) { gittest.Main(m) }

// fixture is a repository whose last commit holds every kind of changed file the review package
// distinguishes, and an uncommitted edit on top.
type fixture struct {
	repo        *source.Repo
	last        *source.Snapshot // rvw last
	branch      *source.Snapshot // rvw branch <first commit>: the same trees as last
	uncommitted *source.Snapshot // rvw uncommitted
	git         *gittest.Repo
}

func write(r *gittest.Repo, name string, lines []string) {
	r.TB.Helper()
	r.Write(name, strings.Join(lines, "\n")+"\n")
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	r := gittest.NewRepo(t)
	write(r, pathA, aOld)
	write(r, pathB, bOld)
	write(r, pathDeleted, delOld)
	write(r, pathRenOld, renOld)
	r.Commit("one")
	first := r.Git("rev-parse", "HEAD")

	write(r, pathA, aNew)
	write(r, pathB, bNew)
	write(r, pathAdded, added)
	write(r, pathLong, longNew)
	write(r, pathTab, []string{"tab"})
	r.Write(pathBinary, "\x00\x01\x02\x00\x03")
	r.Git("rm", "-q", pathDeleted)
	r.Git("mv", pathRenOld, pathRenNew)
	r.Git("add", "-A")
	// APFS refuses a non-UTF-8 file name, so the path goes into the index directly.
	blob := r.StoreBlob("x\n")
	r.Git("update-index", "--add", "--cacheinfo", "100644,"+blob+","+pathNonUTF8)
	r.Git("commit", "-q", "-m", "two")
	write(r, pathA, slices.Concat(aNew, []string{"a uncommitted"}))

	repo := sourcetest.Open(t, r.Dir)
	fx := &fixture{repo: repo, git: r}
	fx.last = sourcetest.Resolve(t, repo, source.Last())
	fx.branch = sourcetest.Resolve(t, repo, sourcetest.Branch(t, first, source.HeadCommit))
	fx.uncommitted = sourcetest.Resolve(t, repo, source.Uncommitted())
	return fx
}

// openStore opens the draft store for key in dir and closes it at cleanup unless the test has.
func openStore(t *testing.T, dir, key string) *review.Store {
	t.Helper()
	st, err := review.OpenStore(dir, key)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// start opens a store in dir for the fixture's last snapshot and starts a session.
func (fx *fixture) start(t *testing.T, dir string, seed review.Seed) (*review.Session, *review.Store) {
	t.Helper()
	return startFresh(t, dir, fx.last, review.Fresh{Seed: seed})
}

func startFresh(t *testing.T, dir string, snap *source.Snapshot, fresh review.Fresh) (*review.Session, *review.Store) {
	t.Helper()
	st := openStore(t, dir, review.DraftKey(snap))
	s, o, err := review.Start(t.Context(), st, snap, fresh)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if o.Resumed() {
		t.Fatal("start resumed a draft; want a new one")
	}
	if path, moved, reason := o.MovedAside(); moved {
		t.Fatalf("start moved a draft aside to %s: %v", path, reason)
	}
	return s, st
}

func parseSeed(t *testing.T, doc string) review.Seed {
	t.Helper()
	seed, err := review.ParseSeed(strings.NewReader(doc))
	if err != nil {
		t.Fatalf("parse seed: %v", err)
	}
	return seed
}

// mustTarget panics on a target the test built wrong; tests build only well-formed targets with
// line, span and file, and check malformed ones through the constructors directly.
func mustTarget(target review.Target, err error) review.Target {
	if err != nil {
		panic(fmt.Sprintf("build target: %v", err))
	}
	return target
}

func line(path string, side review.Side, n int) review.Target {
	return mustTarget(review.LineTarget(path, side, n))
}

func span(path string, side review.Side, start, end int) review.Target {
	return mustTarget(review.RangeTarget(path, side, start, end))
}

func file(path string) review.Target {
	return mustTarget(review.FileTarget(path))
}

var reviewTarget = review.ReviewTarget()

func fileExists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	if err == nil {
		return true
	}
	if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return false
}

// on places a comment where target points in s's snapshot, so tests can name places by path. A
// line or range on a side the file lacks is placed on the file whose display path is target's.
func on(tb testing.TB, s *review.Session, target review.Target) review.Placement {
	tb.Helper()
	if target.Kind() == review.TargetReview {
		return review.OnReview()
	}
	snap := s.Snapshot()
	i := -1
	for k := range snap.FileCount() {
		f := snap.File(k)
		path := f.NewPath
		switch {
		case target.Kind() == review.TargetFile:
			path = f.Path()
		case target.Side() == review.Old:
			path = f.OldPath
		}
		if path == target.Path() {
			i = k
			break
		}
		if i < 0 && f.Path() == target.Path() {
			i = k
		}
	}
	if i < 0 {
		tb.Fatalf("no changed file %q", target.Path())
	}
	start, end := target.Lines()
	switch target.Kind() {
	case review.TargetFile:
		return review.OnFile(i)
	case review.TargetLine:
		return review.OnLine(i, target.Side(), start)
	case review.TargetRange:
		return review.OnRange(i, target.Side(), start, end)
	default:
		return review.OnReview()
	}
}

// versionOf is comment id's current version, as an editor that just loaded it holds.
func versionOf(tb testing.TB, s *review.Session, id string) int64 {
	tb.Helper()
	for _, c := range s.Draft().Comments {
		if c.ID == id {
			return c.Version
		}
	}
	return 0 // no such comment; EditComment reports ErrNoComment
}

// withoutVersions clears the versions, which a restore does not keep.
func withoutVersions(v review.Draft) review.Draft {
	v.Comments = slices.Clone(v.Comments)
	for i := range v.Comments {
		v.Comments[i].Version = 0
	}
	return v
}
