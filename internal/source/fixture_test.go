package source_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

// emptyTree is Git's well-known empty tree ID (SHA-1 repositories).
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

func TestMain(m *testing.M) { gittest.Main(m) }

// repo is a fixture repository that also answers what the tests compare snapshots with.
type repo struct{ *gittest.Repo }

func newRepo(tb testing.TB) *repo {
	tb.Helper()
	return &repo{gittest.NewRepo(tb)}
}

// on returns the fixture bound to t, for use from a subtest.
func (r *repo) on(t *testing.T) *repo {
	t.Helper()
	return &repo{r.On(t)}
}

// uncommittedTree computes the worktree's uncommitted tree independently of any index stat
// cache: a fresh private index loaded from HEAD (or empty when HEAD is unborn) has no stat data,
// so git add -A hashes every file and the tree reflects the worktree's content exactly.
func (r *repo) uncommittedTree(worktree string) string {
	r.TB.Helper()
	wt := r.At(worktree)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(r.TB.TempDir(), "index")}
	from := "HEAD"
	if !wt.Succeeds("rev-parse", "--verify", "--quiet", "HEAD") {
		from = "--empty"
	}
	wt.Raw(env, "read-tree", from)
	wt.Raw(env, "add", "-A")
	return strings.TrimSpace(string(wt.Raw(env, "write-tree")))
}

// resolve opens dir and resolves src in it.
func resolve(t *testing.T, dir string, src source.Source) *source.Snapshot {
	t.Helper()
	return sourcetest.Resolve(t, sourcetest.Open(t, dir), src)
}

func writeFile(p, content string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(content), 0o644)
}

func (r *repo) tree(rev string) string {
	r.TB.Helper()
	return r.Git("rev-parse", "--verify", rev+"^{tree}")
}

// treePaths lists the paths in a tree.
func (r *repo) treePaths(tree string) []string {
	r.TB.Helper()
	out := r.Raw(nil, "ls-tree", "-r", "-z", "--name-only", tree)
	return splitZ(out)
}

func splitZ(out []byte) []string {
	s := strings.TrimSuffix(string(out), "\x00")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\x00")
}

var quiet = slog.New(slog.DiscardHandler)

// change is one changed file as git's name-status output reports it.
type change struct {
	Status  byte
	OldPath string
	NewPath string
}

func (c change) String() string { return fmt.Sprintf("%c %q -> %q", c.Status, c.OldPath, c.NewPath) }

// gitChanges is the oracle for a snapshot's changed files: git diff-tree with the rename
// options of the snapshot diff command, in git's order.
func (r *repo) gitChanges(base, head string) []change {
	r.TB.Helper()
	fields := splitZ(r.Raw(nil, "diff-tree", "-r", "-z", "-M", "-l1000", "--name-status", base, head))
	var out []change
	for i := 0; i < len(fields); {
		st := fields[i][0]
		switch st {
		case 'R':
			out = append(out, change{Status: st, OldPath: fields[i+1], NewPath: fields[i+2]})
			i += 3
		case 'A':
			out = append(out, change{Status: st, NewPath: fields[i+1]})
			i += 2
		case 'D':
			out = append(out, change{Status: st, OldPath: fields[i+1]})
			i += 2
		default:
			out = append(out, change{Status: st, OldPath: fields[i+1], NewPath: fields[i+1]})
			i += 2
		}
	}
	return out
}

func snapshotChanges(snap *source.Snapshot) []change {
	out := make([]change, 0, snap.FileCount())
	for i := range snap.FileCount() {
		f := snap.File(i)
		out = append(out, change{Status: byte(f.Status), OldPath: f.OldPath, NewPath: f.NewPath})
	}
	return out
}

// checkSnapshot compares a snapshot's trees and changed files with git's.
func (r *repo) checkSnapshot(snap *source.Snapshot, wantBase, wantHead string) {
	r.TB.Helper()
	if snap.BaseTree() != wantBase {
		r.TB.Errorf("base tree = %s, want %s", snap.BaseTree(), wantBase)
	}
	if snap.HeadTree() != wantHead {
		r.TB.Errorf("head tree = %s, want %s", snap.HeadTree(), wantHead)
	}
	got, want := snapshotChanges(snap), r.gitChanges(wantBase, wantHead)
	if !slices.Equal(got, want) {
		r.TB.Errorf("changed files:\n got %v\nwant %v", got, want)
	}
}

// numstat is git's line counts keyed by "old\x00new", with the unrenamed side's path filled in
// from the changed-file list.
func (r *repo) numstat(base, head string) map[string]source.LineCount {
	r.TB.Helper()
	out := string(r.Raw(nil, "diff-tree", "-r", "-z", "-M", "-l1000", "--numstat", base, head))
	byPath := map[string]change{}
	for _, c := range r.gitChanges(base, head) {
		if c.Status != 'R' {
			// Unrenamed: one path is empty or both are equal, so max is the path numstat prints.
			byPath[max(c.OldPath, c.NewPath)] = c
		}
	}
	counts := map[string]source.LineCount{}
	for out != "" {
		rec, rest, _ := strings.Cut(out, "\x00")
		fields := strings.SplitN(rec, "\t", 3)
		var c source.LineCount
		if fields[0] == "-" {
			c.Binary = true
		} else {
			c.Added, _ = strconv.Atoi(fields[0])
			c.Deleted, _ = strconv.Atoi(fields[1])
		}
		if fields[2] != "" {
			ch := byPath[fields[2]]
			counts[ch.OldPath+"\x00"+ch.NewPath] = c
			out = rest
			continue
		}
		oldPath, rest, _ := strings.Cut(rest, "\x00")
		newPath, rest, _ := strings.Cut(rest, "\x00")
		counts[oldPath+"\x00"+newPath] = c
		out = rest
	}
	return counts
}

// blobLines splits blob content into lines the way a patch numbers them: on LF only, keeping
// any CR, with a final line without LF counted.
func blobLines(data []byte) []string {
	s := string(data)
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func (r *repo) objectID(rev, path string) string {
	r.TB.Helper()
	return r.Git("rev-parse", "--verify", rev+":"+path)
}

// mode returns the tree entry mode of path at rev.
func (r *repo) mode(rev, path string) source.FileMode {
	r.TB.Helper()
	out := r.Raw(nil, "ls-tree", "-z", rev, "--", path)
	mode, _, _ := strings.Cut(string(out), " ")
	return source.FileMode(mode)
}

// checkHunks verifies a text diff against the two blobs: each hunk's context and deleted lines
// are the old side at its old range, its context and added lines are the new side at its new
// range, and a NoEOL mark sits only on a side's final line when that side lacks a final LF.
func checkHunks(t *testing.T, name string, hunks []source.Hunk, oldData, newData []byte) (added, deleted int) {
	t.Helper()
	oldLines, newLines := blobLines(oldData), blobLines(newData)
	for hi, h := range hunks {
		var oldSide, newSide []string
		for li, l := range h.Lines {
			switch l.Op {
			case source.OpContext:
				oldSide, newSide = append(oldSide, l.Text), append(newSide, l.Text)
			case source.OpDelete:
				oldSide = append(oldSide, l.Text)
				deleted++
			case source.OpAdd:
				newSide = append(newSide, l.Text)
				added++
			default:
				t.Errorf("%s hunk %d line %d: op %q", name, hi, li, l.Op)
			}
			if l.NoEOL {
				checkNoEOL(t, name, h, li, oldSide, newSide, oldData, newData)
			}
		}
		checkSideRange(t, name+" old", hi, oldSide, oldLines, h.OldStart, h.OldCount)
		checkSideRange(t, name+" new", hi, newSide, newLines, h.NewStart, h.NewCount)
	}
	return added, deleted
}

func checkNoEOL(t *testing.T, name string, h source.Hunk, li int, oldSide, newSide []string, oldData, newData []byte) {
	t.Helper()
	l := h.Lines[li]
	onOld := l.Op != source.OpAdd && h.OldStart+len(oldSide)-1 == len(blobLines(oldData)) && !bytes.HasSuffix(oldData, []byte("\n"))
	onNew := l.Op != source.OpDelete && h.NewStart+len(newSide)-1 == len(blobLines(newData)) && !bytes.HasSuffix(newData, []byte("\n"))
	if !onOld && !onNew {
		t.Errorf("%s: NoEOL on line %d %q, which is not a final line without LF", name, li, l.Text)
	}
}

func checkSideRange(t *testing.T, name string, hi int, side, lines []string, start, count int) {
	t.Helper()
	if len(side) != count {
		t.Errorf("%s hunk %d: %d lines, header count %d", name, hi, len(side), count)
		return
	}
	if count == 0 {
		return
	}
	if start < 1 || start-1+count > len(lines) {
		t.Errorf("%s hunk %d: range %d,%d outside %d blob lines", name, hi, start, count, len(lines))
		return
	}
	if want := lines[start-1 : start-1+count]; !slices.Equal(side, want) {
		t.Errorf("%s hunk %d lines:\n got %q\nwant %q", name, hi, side, want)
	}
}

// linesOf returns the texts of snap.Lines, keeping up to LargeBytes of each line.
func linesOf(ctx context.Context, snap *source.Snapshot, i int, side source.Side, from, to int) ([]string, error) {
	quotes, err := snap.Lines(ctx, i, side, []source.LineRange{{Start: from, End: to}}, source.LargeBytes)
	if quotes == nil {
		return nil, err
	}
	lines := quotes[0]
	texts := make([]string, len(lines))
	for k, l := range lines {
		texts[k] = l.Text
	}
	return texts, err
}
