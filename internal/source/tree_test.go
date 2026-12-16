package source_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jacoelho/rvw/internal/source"
)

// files lists the regular files under dir with their contents, by slash path from dir.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			t.Errorf("%s is not a regular file", p)
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestTreeWrite covers REQ-API-002: a side's files under a root are written with their snapshot
// content, export attributes ignored, symlinks and other roots left out.
func TestTreeWrite(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write(".gitattributes", "m/ignored.go export-ignore\nm/subst.go export-subst\n")
	r.write("m/go.mod", "module m\n")
	r.write("m/ignored.go", "package m // old\n")
	r.write("m/subst.go", "package m // $Format:%H$\n")
	r.write("m/p/q.go", "package p\n")
	r.write("other/x.go", "package other\n")
	r.symlink("m/link", "go.mod")
	r.commit("base")
	r.write("m/ignored.go", "package m // new\n")
	r.commit("edit")
	snap := resolve(t, r.dir, source.Last())

	for _, tc := range []struct {
		side source.Side
		want map[string]string
	}{
		{source.SideOld, map[string]string{"m/go.mod": "module m\n", "m/ignored.go": "package m // old\n", "m/subst.go": "package m // $Format:%H$\n", "m/p/q.go": "package p\n"}},
		{source.SideNew, map[string]string{"m/go.mod": "module m\n", "m/ignored.go": "package m // new\n", "m/subst.go": "package m // $Format:%H$\n", "m/p/q.go": "package p\n"}},
	} {
		dir := t.TempDir()
		n, err := snap.Tree(tc.side).Write(t.Context(), "m", dir, 1<<20)
		if err != nil {
			t.Fatalf("%s: Write: %v", tc.side, err)
		}
		got := files(t, dir)
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s: wrote %q; want %q", tc.side, got, tc.want)
		}
		var size int64
		for _, c := range tc.want {
			size += int64(len(c))
		}
		if n != size {
			t.Errorf("%s: Write returned %d bytes; want %d", tc.side, n, size)
		}
	}
}

// TestTreeWriteLimit covers REQ-API-005: a root over the limit fails before anything is written.
func TestTreeWriteLimit(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write("m/a.go", "package m\n")
	r.write("m/b.go", "package m\n")
	r.commit("base")
	r.write("m/a.go", "package m // edit\n")
	r.commit("edit")
	snap := resolve(t, r.dir, source.Last())
	dir := t.TempDir()
	if _, err := snap.Tree(source.SideNew).Write(t.Context(), "m", dir, 20); !errors.Is(err, source.ErrTreeLimit) {
		t.Fatalf("Write over the limit = %v; want ErrTreeLimit", err)
	}
	if got := files(t, dir); len(got) != 0 {
		t.Errorf("Write over the limit wrote %q; want nothing", got)
	}
}

// TestTreeUncommitted covers REQ-API-002: the uncommitted source's new side is the worktree's
// content, and Exists names regular files alone.
func TestTreeUncommitted(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write("m/a.go", "package m\n")
	r.symlink("m/link", "a.go")
	r.commit("base")
	r.write("m/a.go", "package m // worktree\n")
	r.write("m/new.go", "package m\n")
	snap := resolve(t, r.dir, source.Uncommitted())
	tree := snap.Tree(source.SideNew)
	dir := t.TempDir()
	if _, err := tree.Write(t.Context(), "", dir, 1<<20); err != nil {
		t.Fatal(err)
	}
	if got := files(t, dir); got["m/a.go"] != "package m // worktree\n" || got["m/new.go"] != "package m\n" {
		t.Errorf("uncommitted new side = %q; want the worktree's files", got)
	}
	var exists []string
	for _, p := range []string{"m/a.go", "m/new.go", "m", "m/link", "m/missing.go"} {
		ok, err := tree.Exists(t.Context(), p)
		if err != nil {
			t.Fatalf("Exists(%q): %v", p, err)
		}
		if ok {
			exists = append(exists, p)
		}
	}
	if want := []string{"m/a.go", "m/new.go"}; !slices.Equal(exists, want) {
		t.Errorf("Exists holds %q; want %q", exists, want)
	}
}

func TestImmediateFiles(t *testing.T) {
	r := newRepo(t)
	r.write("a.go", "package a\n")
	r.write("nested/x.go", "package x\n")
	r.write("nested/child/y.go", "package y\n")
	r.symlink("nested/link.go", "x.go")
	r.commit("base")
	r.write("b.txt", "text")
	r.commit("head")
	tree := resolve(t, r.dir, source.Last()).Tree(source.SideOld)
	for dir, want := range map[string][]string{".": {"a.go"}, "nested": {"x.go"}, "missing": nil} {
		got, err := tree.Files(t.Context(), dir)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("files in %q = %v, %v, want %v", dir, got, err, want)
		}
	}
}
