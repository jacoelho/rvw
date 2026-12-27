package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// The reasons Tree.Read gives for a file that it does not return.
var (
	ErrNoFile = errors.New("the snapshot has no such regular file")
	ErrLarge  = errors.New("the file exceeds " + LargeLimits)
)

// TreeText is a file of a tree with its content. Text is empty for a file that only the worktree has.
type TreeText struct {
	Path string
	Text []byte
}

// Read returns the content of the regular file at p, a slash-separated path from the tree's root.
func (t Tree) Read(ctx context.Context, p string) ([]byte, error) {
	if !validTreePath(p) {
		return nil, ErrNoFile
	}
	blob, err := t.blob(ctx, p)
	if err != nil {
		return nil, err
	}
	if blob == "" {
		return nil, ErrNoFile
	}
	data, _, err := t.repo.side(ctx, blob)
	if err == nil && data == nil {
		err = ErrLarge
	}
	return data, err
}

// WorktreeDiffers returns the files whose path keep accepts and that the worktree may hold otherwise than
// side's tree, with the tree's content. They include the untracked files that Git does not ignore. A file
// that was only touched may be among them. More than limit bytes are ErrTreeLimit.
func (s *Snapshot) WorktreeDiffers(ctx context.Context, side Side, keep func(path string) bool, limit int64) ([]TreeText, error) {
	tree := s.Tree(side)
	changed, err := s.repo.run.output(ctx, maxTreeListing, nil,
		"diff-index", "--name-only", "-z", "--no-renames", "--ignore-submodules", tree.id, "--")
	if err != nil {
		return nil, err
	}
	untracked, err := s.repo.run.output(ctx, maxTreeListing, nil, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var texts []TreeText
	at := map[string]int{}
	for p := range strings.SplitSeq(string(changed)+string(untracked), "\x00") {
		if _, listed := at[p]; !listed && keep(p) {
			at[p] = len(texts)
			texts = append(texts, TreeText{Path: p})
		}
	}
	if len(texts) == 0 {
		return nil, nil
	}
	files, err := tree.RegularFiles(ctx, func(p string) bool { _, ok := at[p]; return ok })
	if err != nil {
		return nil, err
	}
	err = s.ReadBlobs(ctx, files, func(f TreeFile, body io.Reader) error {
		data, readErr := io.ReadAll(io.LimitReader(body, limit+1))
		if readErr != nil {
			return readErr
		}
		if limit -= int64(len(data)); limit < 0 {
			return fmt.Errorf("the files that differ from the worktree: %w", ErrTreeLimit)
		}
		texts[at[f.Path]].Text = data
		return nil
	})
	return texts, err
}
