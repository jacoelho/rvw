package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// maxTreeListing bounds one recursive ls-tree's output.
const maxTreeListing = 256 << 20

// ErrTreeLimit is wrapped by the errors of Tree.Write and Snapshot.WorktreeDiffers when the files would exceed
// the caller's byte limit.
var ErrTreeLimit = errors.New("files exceed the size limit")

// Tree reads one side of a snapshot: the base tree for SideOld, the head tree for SideNew.
type Tree struct {
	repo *Repo
	id   string
}

// Tree returns side's tree.
func (s *Snapshot) Tree(side Side) Tree {
	if side == SideOld {
		return Tree{repo: s.repo, id: s.baseTree}
	}
	return Tree{repo: s.repo, id: s.headTree}
}

// Exists reports whether the tree holds a regular file at p, a slash-separated path from the
// tree's root.
func (t Tree) Exists(ctx context.Context, p string) (bool, error) {
	blob, err := t.blob(ctx, p)
	return blob != "", err
}

// blob returns the id of the regular file at p, or nothing when the tree has none.
func (t Tree) blob(ctx context.Context, p string) (id string, err error) {
	err = t.list(ctx, []string{p}, listOptions{sizes: true}, func(e treeEntry) error {
		if e.path == p && e.mode.regular() {
			id = e.id
		}
		return nil
	})
	return id, err
}

// Files lists immediate regular file names without reading any blobs.
func (t Tree) Files(ctx context.Context, dir string) ([]string, error) {
	var paths, names []string
	if dir != "." && dir != "" {
		paths = []string{dir + "/"}
	}
	err := t.list(ctx, paths, listOptions{sizes: true}, func(e treeEntry) error {
		if e.mode.regular() && path.Dir(e.path) == path.Clean(dir) {
			names = append(names, path.Base(e.path))
		}
		return nil
	})
	return names, err
}

// Write writes the regular files under directory root ("" for the whole tree) into dir, at
// their paths from the tree's root, with permissions for the current user alone. It writes
// nothing when they total more than limit bytes, and returns the bytes written; when a write
// fails, it returns the bytes of all the files it listed, so a caller bounding the total counts
// whatever part of them reached dir. Symbolic links
// and submodules are not written: a link could name a file outside dir.
func (t Tree) Write(ctx context.Context, root, dir string, limit int64) (int64, error) {
	var pathspecs []string
	if root != "" {
		pathspecs = []string{root}
	}
	var files []treeEntry
	var total int64
	err := t.list(ctx, pathspecs, listOptions{recursive: true, sizes: true}, func(e treeEntry) error {
		if !e.mode.regular() {
			return nil
		}
		if !validTreePath(e.path) {
			return fmt.Errorf("ls-tree: unsafe path %q", e.path)
		}
		total += e.size
		if total > limit {
			return fmt.Errorf("%s: %w (%d bytes)", t.id, ErrTreeLimit, limit)
		}
		files = append(files, e)
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, f := range files {
		if err := t.writeFile(ctx, f, filepath.Join(dir, filepath.FromSlash(f.path))); err != nil {
			return total, err
		}
	}
	return total, nil
}

func (t Tree) writeFile(ctx context.Context, f treeEntry, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // to is under the caller's directory: validTreePath rejects escapes
	if err != nil {
		return err
	}
	err = t.repo.readBlob(ctx, f.id, func(_ int64, body io.Reader) error {
		_, copyErr := io.Copy(out, body)
		return copyErr
	})
	return errors.Join(err, out.Close())
}

// validTreePath reports that p is a relative, clean, slash-separated path naming no parent.
func validTreePath(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../") &&
		!strings.Contains(p, "\x00")
}

// TreeFile is a regular file of a tree. Blob names its content for Snapshot.ReadBlobs.
type TreeFile struct {
	Path, Blob string
}

// RegularFiles returns the regular files of the whole tree whose path keep accepts, in Git's order.
func (t Tree) RegularFiles(ctx context.Context, keep func(path string) bool) ([]TreeFile, error) {
	var files []TreeFile
	err := t.list(ctx, nil, listOptions{recursive: true}, func(e treeEntry) error {
		if e.mode.regular() && keep(e.path) {
			files = append(files, TreeFile{Path: e.path, Blob: e.id})
		}
		return nil
	})
	return files, err
}

type treeEntry struct {
	mode     FileMode
	id, path string
	size     int64
}

// listOptions is what list reports. Without recursive, a pathspec naming a directory lists the
// directory itself, not the files below it. Git reads sizes from each object, so an absent blob
// fails a list with sizes.
type listOptions struct{ recursive, sizes bool }

// list runs ls-tree over pathspecs from the tree's root.
func (t Tree) list(ctx context.Context, pathspecs []string, opts listOptions, fn func(treeEntry) error) error {
	args, columns := []string{"ls-tree", "-z", "--full-tree"}, 3
	if opts.recursive {
		args = append(args, "-r")
	}
	if opts.sizes {
		args, columns = append(args, "-l"), 4
	}
	args = append(append(args, t.id, "--"), pathspecs...)
	out, err := t.repo.run.output(ctx, maxTreeListing, nil, args...)
	if err != nil {
		return err
	}
	// -z -l records: "<mode> SP <type> SP <object> SP+ <size> TAB <path> NUL"; size is "-" for a
	// tree or submodule. Without -l there is no size.
	for rest := out; len(rest) > 0; {
		rec, after, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return fmt.Errorf("ls-tree: unterminated record %q", truncate(rest, 40))
		}
		rest = after
		meta, p, ok := bytes.Cut(rec, []byte{'\t'})
		fields := strings.Fields(string(meta))
		if !ok || len(fields) != columns {
			return fmt.Errorf("ls-tree: malformed record %q", truncate(rec, 40))
		}
		mode, modeErr := treeMode(fields[0], fields[1])
		if modeErr != nil {
			return modeErr
		}
		e := treeEntry{mode: mode, id: fields[2], path: string(p)}
		if columns == 4 {
			if e.size, err = listedSize(fields[3]); err != nil {
				return fmt.Errorf("%s: %w", truncate(p, 200), err)
			}
		}
		if err := fn(e); err != nil {
			return err
		}
	}
	return nil
}

// listedSize parses the size column of ls-tree -l.
func listedSize(column string) (int64, error) {
	switch column {
	case "-":
		return 0, nil
	case "BAD": // git could not read the object
		return 0, ErrMissing
	}
	size, err := strconv.ParseInt(column, 10, 64)
	if err != nil || size < 0 {
		return 0, fmt.Errorf("ls-tree: bad size %q", column)
	}
	return size, nil
}
