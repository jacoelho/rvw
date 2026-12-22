//go:build darwin

// Package support builds rvw and runs it in isolated worlds for the acceptance tests.
package support

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// buildLimit bounds one build or one read of the repository's history.
const buildLimit = 5 * time.Minute

// ModuleRoot returns the directory of the module the test belongs to.
func ModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the working directory")
		}
		dir = parent
	}
}

// BuildCurrent builds rvw from the working tree and returns the binary's path.
func BuildCurrent(t *testing.T) string {
	t.Helper()
	root := ModuleRoot(t)
	dependOnSources(t, root)
	return build(t, root)
}

// BuildCommit builds rvw from a commit and returns the binary's path and the directory that holds
// the commit's files. It reads the commit with git archive, so the repository stays unchanged. It
// fails the test when the clone does not hold the commit.
func BuildCommit(t *testing.T, commit string) (binary, source string) {
	t.Helper()
	root := ModuleRoot(t)
	ctx, cancel := context.WithTimeout(t.Context(), buildLimit)
	defer cancel()
	if out, err := repositoryGit(ctx, root, "cat-file", "-e", commit+"^{commit}").CombinedOutput(); err != nil {
		t.Fatalf("commit %s is not in this clone, so there is no build to compare with; fetch the full history "+
			"(git fetch --unshallow, or fetch-depth: 0 for actions/checkout): %v: %s", commit, err, out)
	}
	source = t.TempDir()
	archive := filepath.Join(t.TempDir(), "commit.tar")
	if out, err := repositoryGit(ctx, root, "archive", "--format=tar", "--output="+archive, commit).CombinedOutput(); err != nil {
		t.Fatalf("git archive %s: %v: %s", commit, err, out)
	}
	if out, err := exec.CommandContext(ctx, "tar", "-xf", archive, "-C", source).CombinedOutput(); err != nil { //nolint:gosec // Both paths are test directories.
		t.Fatalf("extract %s: %v: %s", commit, err, out)
	}
	return build(t, source), source
}

func repositoryGit(ctx context.Context, root string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...) //nolint:gosec // The tests name the arguments.
	cmd.Env = append(withoutVariables(os.Environ(), isGitVariable), "GIT_OPTIONAL_LOCKS=0")
	return cmd
}

func build(t *testing.T, source string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), buildLimit)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "rvw")
	// -trimpath keeps the source directory out of the build cache key, so a commit extracted into
	// another temporary directory is not compiled again. -buildvcs=false keeps git status, which
	// can write the index, out of the build.
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", binary, "./cmd/rvw") //nolint:gosec // The path is a test directory.
	cmd.Dir = source
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build rvw in %s: %v\n%s", source, err, out)
	}
	return binary
}

// dependOnSources reads the directories rvw is built from. Go's test cache reuses a result while the
// files the test itself looked at are unchanged, and it does not see what go build reads.
func dependOnSources(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{"go.mod", "go.sum", "cmd", "internal", "web"} {
		err := filepath.WalkDir(filepath.Join(root, name), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			_, err = os.Stat(path)
			return err
		})
		if err != nil {
			t.Fatalf("read the sources of rvw: %v", err)
		}
	}
}

func isGitVariable(name string) bool { return strings.HasPrefix(name, "GIT_") }

func withoutVariables(env []string, drop func(name string) bool) []string {
	kept := make([]string, 0, len(env))
	for _, entry := range env {
		if name, _, _ := strings.Cut(entry, "="); !drop(name) {
			kept = append(kept, entry)
		}
	}
	return kept
}
