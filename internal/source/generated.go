package source

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// generatedMarker is the Go generated-code comment (go.dev/s/generatedcode); a trailing CR is
// allowed so CRLF files match. packageClause ends the search: a marker counts only before it.
const (
	generatedMarker = `^// Code generated .* DO NOT EDIT\.` + "\r?$"
	packageClause   = `^package[[:space:]]`
	markerPrefix    = "// Code generated "
)

// GoGenerated reports which changed files are generated Go files: a .go path, stored as a regular
// file, whose shown side (the new blob, or the old blob when deleted) has a line matching
// `^// Code generated .* DO NOT EDIT\.$` before its first package clause line. The result
// has length FileCount() and is indexed like File. Vendored files are never examined and are
// false, so a file is never both vendored and generated (vendoring takes precedence); files with
// a missing blob, submodules, symlinks and other paths are false too. Git reads the blobs, one
// `git grep` per tree batched by pathspec size; nothing is retained. On error it returns nil.
//
// Approximation: a line starting `package` inside a leading block comment ends the search, so
// such a file is not marked generated.
func (s *Snapshot) GoGenerated(ctx context.Context) ([]bool, error) {
	out := make([]bool, len(s.files))
	err := s.displayedBatches(func(i int, f ChangedFile) bool {
		path, regular := f.RegularPath(f.displayedSide())
		return !f.Missing && !f.Submodule() && s.vendored[i] == "" && regular && strings.HasSuffix(path, ".go")
	}, func(tree string, paths []string, index map[string]int) error {
		return s.grepGenerated(ctx, tree, paths, index, out)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// displayedBatches calls yield with the displayed paths of the files keep accepts, for one command
// at a time: the head tree's before the base tree's, in file-index order, split by pathspecBatches.
// Paths are unique within one tree, so index maps each of tree's paths to its file. It stops at
// yield's first error.
func (s *Snapshot) displayedBatches(keep func(i int, f ChangedFile) bool, yield func(tree string, paths []string, index map[string]int) error) error {
	for _, side := range []Side{SideNew, SideOld} {
		var paths []string
		index := map[string]int{}
		for i, f := range s.files {
			if f.displayedSide() == side && keep(i, f) {
				paths = append(paths, f.Path())
				index[f.Path()] = i
			}
		}
		err := pathspecBatches(paths, func(batch []string) error { return yield(s.Tree(side).id, batch, index) })
		if err != nil {
			return err
		}
	}
	return nil
}

// grepGenerated runs one git grep over pathspecs in tree and marks the files whose first match
// is the marker. Options a user's grep configuration could change are set explicitly, and -a
// keeps binary blobs in the record format.
func (s *Snapshot) grepGenerated(ctx context.Context, tree string, pathspecs []string, index map[string]int, out []bool) error {
	args := append([]string{
		"grep", "-a", "-z", "-m", "1", noColor, "--no-line-number", "--no-column", "-E",
		"-e", generatedMarker, "-e", packageClause, tree, "--",
	}, pathspecs...)
	_, err := s.repo.run.stream(ctx, maxRawOutput, nil, nil, func(r *bufio.Reader) error {
		return parseGrep(r, tree+":", func(path string, marker bool) error {
			i, ok := index[path]
			if !ok {
				return fmt.Errorf("git grep: unexpected path %q", path)
			}
			out[i] = marker
			return nil
		})
	}, args...)
	if exitedWith(err, 1) {
		return nil // no line matched in any file
	}
	return err
}

// parseGrep reads `git grep -z` records `<tree>:<path>\0<text>\n`. Paths may hold ':' and LF,
// so the tree prefix is stripped by length and the path read up to NUL. The text is classified
// by its prefix and the rest discarded, since a matched line can be arbitrarily long.
func parseGrep(r *bufio.Reader, prefix string, emit func(path string, marker bool) error) error {
	for {
		rec, err := r.ReadString(0)
		if errors.Is(err, io.EOF) && rec == "" {
			return nil
		}
		if err != nil {
			return fmt.Errorf("git grep: %w", err)
		}
		path, ok := strings.CutPrefix(strings.TrimSuffix(rec, "\x00"), prefix)
		if !ok {
			return fmt.Errorf("git grep: malformed record %q", truncate([]byte(rec), 80))
		}
		head, err := r.Peek(len(markerPrefix))
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
			return fmt.Errorf("git grep: %w", err)
		}
		marker := string(head) == markerPrefix
		for {
			_, err := r.ReadSlice('\n')
			if err == nil {
				break
			}
			if errors.Is(err, bufio.ErrBufferFull) {
				continue
			}
			return fmt.Errorf("git grep: truncated record for %q: %w", truncate([]byte(path), 80), err)
		}
		if err := emit(path, marker); err != nil {
			return err
		}
	}
}
