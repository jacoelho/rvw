package round_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

func TestMain(m *testing.M) { gittest.Main(m) }

// uncommitted resolves the uncommitted changes of repo's worktree.
func uncommitted(t *testing.T, repo *source.Repo) *source.Snapshot {
	t.Helper()
	return sourcetest.Resolve(t, repo, source.Uncommitted())
}

// lines returns "<prefix>1\n" .. "<prefix>n\n".
func lines(prefix string, n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%s%d\n", prefix, i)
	}
	return b.String()
}

// Object IDs for ledgers that never reach git: distinct, valid, and recognisable in failures.
const (
	tree1 = "1111111111111111111111111111111111111111"
	tree2 = "2222222222222222222222222222222222222222"
	tree3 = "3333333333333333333333333333333333333333"
	blobA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	blobB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	blobC = "cccccccccccccccccccccccccccccccccccccccc"
)

// objectID returns a valid object ID made from n, distinct for distinct n.
func objectID(n int) string { return fmt.Sprintf("%040x", n+1) }

// fakeRefs is a recording Refs whose refs carry commit dates truncated to whole seconds, as git
// stores them, and a fresh commit ID per write. Like git, it writes or deletes a ref only while it
// holds the expected commit. It is safe for concurrent use.
type fakeRefs struct {
	// onKeep and onDelete, when set, run at the start of each call; their error is the call's.
	onKeep   func() error
	onDelete func() error
	refs     map[string]source.RetentionRef
	keeps    []string
	deletes  [][]string
	// history is every ref value written, so UndoKeep can restore one.
	history []source.RetentionRef
	commits int
	mu      sync.Mutex
}

func newFakeRefs() *fakeRefs { return &fakeRefs{refs: map[string]source.RetentionRef{}} }

func (f *fakeRefs) KeepTrees(_ context.Context, ref, base, head string, at time.Time) (source.RefUpdate, error) {
	if f.onKeep != nil {
		if err := f.onKeep(); err != nil {
			return source.RefUpdate{}, err
		}
	}
	if !strings.HasSuffix(ref, "/"+base+"-"+head) {
		return source.RefUpdate{}, fmt.Errorf("fake: ref %q does not name trees %s-%s", ref, base, head)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commits++
	u := source.RefUpdate{Name: ref, Old: f.refs[ref].Commit, New: fmt.Sprintf("%040x", 1<<32+f.commits)}
	f.keeps = append(f.keeps, ref)
	f.refs[ref] = source.RetentionRef{Name: ref, Commit: u.New, Committed: at.Truncate(time.Second)}
	f.history = append(f.history, f.refs[ref])
	return u, nil
}

func (f *fakeRefs) UndoKeep(_ context.Context, u source.RefUpdate) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refs[u.Name].Commit != u.New {
		return fmt.Errorf("fake: %s no longer holds %s", u.Name, u.New)
	}
	if u.Old == "" {
		delete(f.refs, u.Name)
		return nil
	}
	k := slices.IndexFunc(f.history, func(r source.RetentionRef) bool { return r.Name == u.Name && r.Commit == u.Old })
	if k < 0 {
		return fmt.Errorf("fake: %s never held %s", u.Name, u.Old)
	}
	f.refs[u.Name] = f.history[k]
	return nil
}

func (f *fakeRefs) RetentionRefs(context.Context) ([]source.RetentionRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Collect(maps.Values(f.refs)), nil
}

func (f *fakeRefs) DeleteRefs(_ context.Context, refs []source.RetentionRef) error {
	if f.onDelete != nil {
		if err := f.onDelete(); err != nil {
			return err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	names := make([]string, len(refs))
	for k, r := range refs {
		if f.refs[r.Name].Commit != r.Commit {
			return fmt.Errorf("fake: %s does not hold %s", r.Name, r.Commit)
		}
		names[k] = r.Name
	}
	f.deletes = append(f.deletes, names)
	for _, n := range names {
		delete(f.refs, n)
	}
	return nil
}

// set points ref at a commit dated at, as another session would.
func (f *fakeRefs) set(ref string, at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commits++
	r := source.RetentionRef{Name: ref, Commit: fmt.Sprintf("%040x", 1<<32+f.commits), Committed: at.Truncate(time.Second)}
	f.history = append(f.history, r)
	f.refs[ref] = r
}

// names returns the refs held, sorted.
func (f *fakeRefs) names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.refs))
	for n := range f.refs {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func (f *fakeRefs) keepCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.keeps)
}

// openStore opens a store for a fixed fictitious worktree in a fresh directory.
func openStore(t *testing.T) *round.Store {
	t.Helper()
	return openStoreIn(t, t.TempDir(), "/repo/.git", "/repo")
}

func openStoreIn(t *testing.T, dir, commonDir, worktree string) *round.Store {
	t.Helper()
	s, err := round.OpenStore(dir, commonDir, worktree)
	if err != nil {
		t.Fatalf("OpenStore(%s, %s, %s): %v", dir, commonDir, worktree, err)
	}
	return s
}

// load loads the ledger as of now and fails on any error.
func load(t *testing.T, s *round.Store, now time.Time) round.Ledger {
	t.Helper()
	l, err := s.Load(now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return l
}

func record(t *testing.T, s *round.Store, refs round.Refs, d round.Delivery) {
	t.Helper()
	if err := s.Record(t.Context(), refs, d); err != nil {
		t.Fatalf("Record(at %v): %v", d.At, err)
	}
}

func readFile(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// dirNames lists dir's entries.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// t0 is a whole-second time the bound tests count from.
var t0 = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

// regular returns a regular file's side.
func regular(id string) source.Blob { return source.Blob{Mode: "100644", ID: id} }

// marked returns a delivery, at the given time, of snapshot snap marking each key with its version.
func marked(at time.Time, snap round.Snapshot, versions map[round.FileKey]source.FileVersion) round.Delivery {
	d := round.Delivery{At: at, Snapshot: snap, Reviewed: map[round.FileKey]round.Reviewed{}}
	for k, v := range versions {
		d.Reviewed[k] = round.Reviewed{At: at, Snapshot: snap, Version: v}
	}
	return d
}

func modified(path string) round.FileKey { return round.FileKey{OldPath: path, NewPath: path} }

func modVersion(oldID, newID string) source.FileVersion {
	return source.FileVersion{Old: regular(oldID), New: regular(newID)}
}
