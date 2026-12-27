package gittest

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Repo is a repository driven by the git executable. Its tests run under Main.
type Repo struct {
	TB testing.TB
	// Dir is the worktree, with its symbolic links resolved.
	Dir string
}

// NewRepo returns an empty repository on branch main, which the test's cleanup removes.
func NewRepo(tb testing.TB) *Repo {
	tb.Helper()
	dir, err := filepath.EvalSymlinks(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	r := &Repo{TB: tb, Dir: dir}
	r.Git("init", "-q", "-b", "main")
	return r
}

// On returns the repository bound to tb, for use from a subtest.
func (r *Repo) On(tb testing.TB) *Repo {
	tb.Helper()
	return &Repo{TB: tb, Dir: r.Dir}
}

// At returns the repository of another worktree or clone, in dir.
func (r *Repo) At(dir string) *Repo { return &Repo{TB: r.TB, Dir: dir} }

// Run runs git in the worktree with stdin and the variables in env, and returns its standard output.
func (r *Repo) Run(env []string, stdin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(context.WithoutCancel(r.TB.Context()), "git", args...) //nolint:gosec // The tests name the arguments.
	cmd.Dir, cmd.Env, cmd.Stdin = r.Dir, slices.Concat(repoEnv, env), strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s in %s: %w: %s", strings.Join(args, " "), r.Dir, err, stderr.String())
	}
	return stdout.Bytes(), nil
}

// Raw runs git with the variables in env and returns its standard output unchanged.
func (r *Repo) Raw(env []string, args ...string) []byte {
	r.TB.Helper()
	out, err := r.Run(env, "", args...)
	if err != nil {
		r.TB.Fatal(err)
	}
	return out
}

// Git runs git and returns its standard output without the final newline.
func (r *Repo) Git(args ...string) string {
	r.TB.Helper()
	return r.GitStdin("", args...)
}

// Succeeds reports whether git succeeds.
func (r *Repo) Succeeds(args ...string) bool {
	_, err := r.Run(nil, "", args...)
	return err == nil
}

// GitStdin is Git with a standard input.
func (r *Repo) GitStdin(stdin string, args ...string) string {
	r.TB.Helper()
	out, err := r.Run(nil, stdin, args...)
	if err != nil {
		r.TB.Fatal(err)
	}
	return strings.TrimSuffix(string(out), "\n")
}

// Path returns the file name of a path in the worktree.
func (r *Repo) Path(path string) string { return filepath.Join(r.Dir, filepath.FromSlash(path)) }

// Write writes a file, creating its directories.
func (r *Repo) Write(path, content string) {
	r.TB.Helper()
	full := r.Path(path)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		r.TB.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		r.TB.Fatal(err)
	}
}

// Remove removes a file.
func (r *Repo) Remove(path string) {
	r.TB.Helper()
	if err := os.Remove(r.Path(path)); err != nil {
		r.TB.Fatal(err)
	}
}

// Commit commits every change in the worktree, also when there is none, and returns the commit ID.
func (r *Repo) Commit(message string) string {
	r.TB.Helper()
	r.Git("add", "-A")
	r.Git("commit", "-q", "--allow-empty", "--no-verify", "-m", message)
	return r.Git("rev-parse", "HEAD")
}

// StoreBlob writes an object with content and returns its ID.
func (r *Repo) StoreBlob(content string) string {
	r.TB.Helper()
	return r.GitStdin(content, "hash-object", "-w", "--stdin")
}

// Blob returns the content git stores for path at rev.
func (r *Repo) Blob(rev, path string) []byte {
	r.TB.Helper()
	return r.Raw(nil, "cat-file", "blob", rev+":"+path)
}

// RemoveBlob deletes the loose object of path at rev. Git can read a missing new-side blob back from an unchanged
// worktree file, so a test that needs git to fail removes an old-side blob.
func (r *Repo) RemoveBlob(rev, path string) {
	r.TB.Helper()
	if err := os.Remove(r.looseObject(rev, path)); err != nil {
		r.TB.Fatalf("remove the blob of %.20s… at %s: %v", path, rev, err)
	}
}

// HideBlob moves the loose object of path at rev out of the object database, so reading it fails, until restore
// or the test's cleanup puts it back.
func (r *Repo) HideBlob(rev, path string) (restore func()) {
	r.TB.Helper()
	object := r.looseObject(rev, path)
	aside := filepath.Join(r.TB.TempDir(), "object")
	if err := os.Rename(object, aside); err != nil {
		r.TB.Fatal(err)
	}
	restored := false
	restore = func() {
		if restored {
			return
		}
		restored = true
		if err := os.Rename(aside, object); err != nil {
			r.TB.Error(err)
		}
	}
	r.TB.Cleanup(restore)
	return restore
}

func (r *Repo) looseObject(rev, path string) string {
	r.TB.Helper()
	id := r.Git("rev-parse", "--verify", rev+":"+path)
	return r.Path(".git/objects/" + id[:2] + "/" + id[2:])
}
