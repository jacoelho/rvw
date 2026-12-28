package source_test

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

// snapshotView is everything a snapshot reports, read through the exported API.
type snapshotView struct {
	Base, Head string
	Files      []source.ChangedFile
	Diffs      []source.FileDiff
	Counts     map[int]source.LineCount
	Searches   map[string]source.SearchResult
	Renames    source.RenameDetection
}

// viewTexts are the searches a snapshotView records: a common word, an ASCII-cased one, and
// non-ASCII text whose case a UTF-8 locale would fold.
var viewTexts = []string{"line", "LINE", "élan", "ÉLAN"}

func view(t *testing.T, snap *source.Snapshot) snapshotView {
	t.Helper()
	v := snapshotView{Base: snap.BaseTree(), Head: snap.HeadTree(), Counts: map[int]source.LineCount{}, Renames: snap.RenameDetection()}
	for i := range snap.FileCount() {
		f := snap.File(i)
		v.Files = append(v.Files, f)
		d, err := snap.Diff(t.Context(), i)
		if err != nil {
			t.Fatalf("Diff(%s): %v", f.Path(), err)
		}
		v.Diffs = append(v.Diffs, d)
	}
	err := snap.NumStat(t.Context(), func(i int, c source.LineCount) { v.Counts[i] = c })
	if err != nil {
		t.Fatalf("NumStat: %v", err)
	}
	v.Searches = map[string]source.SearchResult{}
	for _, text := range viewTexts {
		v.Searches[text] = search(t, snap, text)
	}
	return v
}

// TestResolveIgnoresHostileConfigurationAndEnvironment checks that repository configuration that
// changes porcelain diff or grep output, inherited Git variables and the locale leave the
// snapshot, its hunks, its line counts and its search results unchanged. It is not parallel because it sets process environment variables.
func TestResolveIgnoresHostileConfigurationAndEnvironment(t *testing.T) {
	r := newRepo(t)
	var long strings.Builder
	for i := range 40 {
		long.WriteString("line " + string(rune('a'+i%26)) + "\n")
	}
	r.Write("sub/dir/code.txt", long.String())
	r.Write("blank.txt", "one\n\ntwo\n\nthree\n")
	r.Write("moved.txt", "keep 1\nkeep 2\nkeep 3\nkeep 4\nkeep 5\n")
	r.Write("x[ab].txt", "glob\n")
	r.Write("xa.txt", "plain\n")
	r.Write("café.txt", "accent\n")
	r.Commit("base")
	r.Write("sub/dir/code.txt", strings.Replace(strings.Replace(long.String(), "line e\n", "line E\n", 1), "line t\n", "", 1))
	r.Write("blank.txt", "one\n\nTWO!\n\nthree\n") // size differs: see TestUncommittedSeesSameSizeEdit
	r.Remove("moved.txt")
	r.Write("renamed.txt", "keep 1\nkeep 2\nkeep 3\nkeep 4\nkeep 5\n")
	r.Write("x[ab].txt", "glob changed\n")
	r.Write("xa.txt", "plain changed\n")
	r.Write("café.txt", "accent changed\n")
	r.Write("accent.txt", "élan\nÉLAN\nLINE upper\n")

	want := view(t, resolve(t, r.Dir, source.Uncommitted()))
	if want.Renames != source.RenameDetectionFull {
		t.Fatal("fixture: renames not detected under a clean configuration")
	}
	if n := len(want.Searches["élan"].Matches); n != 1 {
		t.Fatalf("fixture: élan matches %d lines under a clean configuration, want 1", n)
	}

	for _, kv := range [][2]string{
		{"diff.noprefix", "true"},
		{"diff.mnemonicPrefix", "true"},
		{"diff.relative", "true"},
		{"diff.suppressBlankEmpty", "true"},
		{"diff.renames", "false"},
		{"diff.context", "0"},
		{"diff.interHunkContext", "10"},
		{"diff.external", "false"},
		{"diff.hostile.textconv", "tr a-z A-Z"},
		{"color.ui", "always"},
		{"color.diff", "always"},
		{"core.quotePath", "false"},
		{"core.pager", "false"},
		{"pager.diff-tree", "true"},
		{"alias.diff-tree", "log"},
		{"grep.patternType", "perl"},
		{"grep.lineNumber", "false"},
		{"grep.column", "false"},
		{"color.grep", "always"},
		{"submodule.recurse", "true"},
	} {
		r.Git("config", kv[0], kv[1])
	}
	if err := writeFile(r.Path(".git/info/attributes"), "*.txt diff=hostile\n"); err != nil {
		t.Fatal(err)
	}

	decoy := newRepo(t)
	decoy.Write("decoy.txt", "decoy\n")
	decoy.Commit("decoy")
	for k, v := range map[string]string{
		"GIT_DIR":                          decoy.Path(".git"),
		"GIT_WORK_TREE":                    decoy.Dir,
		"GIT_INDEX_FILE":                   decoy.Path(".git/index"),
		"GIT_COMMON_DIR":                   decoy.Path(".git"),
		"GIT_OBJECT_DIRECTORY":             decoy.Path(".git/objects"),
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": decoy.Path(".git/objects"),
		"GIT_EXTERNAL_DIFF":                "false",
		"GIT_DIFF_OPTS":                    "-u0",
		"GIT_CONFIG_PARAMETERS":            "'diff.noprefix'='true'",
		"GIT_CONFIG_COUNT":                 "1",
		"GIT_CONFIG_KEY_0":                 "diff.context",
		"GIT_CONFIG_VALUE_0":               "0",
		"GIT_GLOB_PATHSPECS":               "1",
		"GIT_ICASE_PATHSPECS":              "1",
		"GIT_PAGER":                        "false",
		"PAGER":                            "false",
		"LANG":                             "en_US.UTF-8",
		"LC_ALL":                           "en_US.UTF-8",
	} {
		t.Setenv(k, v)
	}

	got := view(t, resolve(t, r.Path("sub/dir"), source.Uncommitted()))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("hostile configuration changed the snapshot:\n got %+v\nwant %+v", got, want)
	}
}

// repoState is what must stay unchanged after building an uncommitted snapshot: index bytes, refs,
// configuration, status, every file under the Git directory except objects, and the worktree's
// files.
type repoState struct {
	Index    string
	Refs     string
	Status   string
	GitFiles map[string]string
	Worktree map[string]string
}

func (r *repo) state(worktree string) repoState {
	r.TB.Helper()
	wt := r.At(worktree)
	index := wt.Git("rev-parse", "--path-format=absolute", "--git-path", "index")
	common := wt.Git("rev-parse", "--path-format=absolute", "--git-common-dir")
	noLocks := []string{"GIT_OPTIONAL_LOCKS=0"}
	return repoState{
		Index: hashFile(r.TB, index),
		Refs: string(wt.Raw(noLocks, "for-each-ref", "--format=%(refname) %(objectname) %(symref)")) +
			string(wt.Raw(noLocks, "rev-parse", "HEAD")) +
			string(wt.Raw(noLocks, "symbolic-ref", "-q", "HEAD")),
		Status:   string(wt.Raw(noLocks, "status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignored")),
		GitFiles: hashTree(r.TB, common, func(rel string) bool { return rel == "objects" }),
		Worktree: hashTree(r.TB, worktree, func(rel string) bool { return rel == ".git" }),
	}
}

func hashFile(tb testing.TB, p string) string {
	tb.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		tb.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// hashTree maps every file under root, except skipped top-level entries, to its mode and hash.
func hashTree(tb testing.TB, root string, skip func(rel string) bool) map[string]string {
	tb.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel != "." && skip(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h := info.Mode().String()
		if d.Type().IsRegular() {
			h += " " + hashFile(tb, p)
		}
		out[rel] = h
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	return out
}

// TestUncommittedSnapshotLeavesRepositoryUnchanged checks that building the uncommitted tree from
// a private index copy leaves the repository's repoState unchanged. It is not parallel because it
// points TMPDIR at a directory it inspects.
func TestUncommittedSnapshotLeavesRepositoryUnchanged(t *testing.T) {
	variants := []struct {
		name  string
		setup func(r *repo) (worktree string)
	}{
		{"plain", func(r *repo) string { return r.Dir }},
		{"split index", func(r *repo) string {
			r.Git("config", "core.splitIndex", "true")
			r.Git("update-index", "--split-index")
			r.Write("after-split.txt", "x\n")
			r.Git("add", "after-split.txt")
			return r.Dir
		}},
		{"linked worktree", func(r *repo) string {
			wt := r.Path("../linked")
			r.Git("worktree", "add", "-q", "-b", "linked", wt, "feature")
			if err := writeFile(wt+"/a.txt", "changed in linked\n"); err != nil {
				r.TB.Fatal(err)
			}
			if err := writeFile(wt+"/linked-new.txt", "untracked\n"); err != nil {
				r.TB.Fatal(err)
			}
			return wt
		}},
	}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			r := forkFixture(t)
			r.Git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
			worktree := v.setup(r)
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			before := r.state(worktree)
			// Resolving, then checking for changes (REQ-SES-010), writes nothing but objects; closing
			// the snapshot deletes its private index.
			resolveAndCheck := func(src source.Source) {
				snap := resolve(t, worktree, src)
				if changed, err := snap.Changed(t.Context()); err != nil || changed {
					t.Errorf("%s: Changed = %v, %v; want false", src, changed, err)
				}
				if err := snap.Close(); err != nil {
					t.Errorf("%s: Close: %v", src, err)
				}
			}
			for _, src := range []source.Source{source.Uncommitted(), sourcetest.Branch(t, "main", source.HeadUncommitted)} {
				resolveAndCheck(src)
				if after := r.state(worktree); !reflect.DeepEqual(after, before) {
					t.Errorf("%s changed the repository:\nbefore %+v\n after %+v", src, before, after)
				}
			}
			ref, err := sourcetest.Open(t, worktree).OriginHead(t.Context())
			if err != nil {
				t.Fatalf("OriginHead: %v", err)
			}
			resolveAndCheck(sourcetest.Branch(t, ref, source.HeadUncommitted))
			if after := r.state(worktree); !reflect.DeepEqual(after, before) {
				t.Errorf("OriginHead and resolving its target changed the repository:\nbefore %+v\n after %+v", before, after)
			}
			entries, err := os.ReadDir(tmp)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("temporary files remain in TMPDIR: %v", entries)
			}
		})
	}
}
