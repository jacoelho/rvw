//go:build darwin

// Package support builds rvw and runs it in isolated worlds for the acceptance tests.
package support

import (
	"context"
	"errors"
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
	return build(t, root, "-buildvcs=false")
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
	return build(t, source, "-buildvcs=false"), source
}

// BuildNeighbours builds rvw twice, from two commits that follow each other, and returns the binaries'
// paths. The first holds the working tree and the second changes one more source file. Both record
// their commit. The commits are made in a clone, so the repository stays unchanged.
func BuildNeighbours(t *testing.T) (first, second string) {
	t.Helper()
	root := ModuleRoot(t)
	dependOnSources(t, root)
	ctx, cancel := context.WithTimeout(t.Context(), buildLimit)
	defer cancel()
	clone := filepath.Join(t.TempDir(), "clone")
	mustRun(t, repositoryGit(ctx, root, "clone", "-q", "--no-checkout", root, clone))
	files := mustRun(t, repositoryGit(ctx, root, "ls-files", "-z", "--cached", "--others", "--exclude-standard"))
	for name := range strings.SplitSeq(strings.TrimSuffix(files, "\x00"), "\x00") {
		copyFile(t, filepath.Join(root, name), filepath.Join(clone, name))
	}
	commit(ctx, t, clone, "the working tree")
	first = build(t, clone, "-buildvcs=true")

	const changed = "cmd/rvw/main.go"
	source, err := os.ReadFile(filepath.Join(clone, changed)) //nolint:gosec // The path is in a test directory.
	if err != nil {
		t.Fatal(err)
	}
	source = append(source, "\nfunc init() {\n\tif len(os.Args) == 0 {\n\t\tpanic(\"started without a name\")\n\t}\n}\n"...)
	if err := os.WriteFile(filepath.Join(clone, changed), source, 0o600); err != nil { //nolint:gosec // The path is in a test directory.
		t.Fatal(err)
	}
	commit(ctx, t, clone, "one more change")
	return first, build(t, clone, "-buildvcs=true")
}

func commit(ctx context.Context, t *testing.T, repo, message string) {
	t.Helper()
	mustRun(t, repositoryGit(ctx, repo, "add", "-A"))
	cmd := repositoryGit(ctx, repo, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "gc.auto=0",
		"-c", "maintenance.auto=false", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
		"commit", "-q", "--allow-empty", "-m", message)
	mustRun(t, cmd)
}

func mustRun(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			t.Fatalf("%v: %v: %s", cmd.Args, err, exit.Stderr)
		}
		t.Fatalf("%v: %v", cmd.Args, err)
	}
	return string(out)
}

// copyFile copies a file of the working tree. A tracked file that the working tree lacks is left out.
func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from) //nolint:gosec // The path is one that git lists.
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o600); err != nil { //nolint:gosec // The path is one that git lists, below a test directory.
		t.Fatal(err)
	}
}

func repositoryGit(ctx context.Context, root string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...) //nolint:gosec // The tests name the arguments.
	cmd.Env = append(withoutVariables(os.Environ(), isGitVariable), "GIT_OPTIONAL_LOCKS=0")
	return cmd
}

// build builds rvw from the files in source. The flag -buildvcs=false keeps git status, which can write
// the index, out of the build.
func build(t *testing.T, source, versionControl string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), buildLimit)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "rvw")
	// -trimpath keeps the source directory out of the build cache key, so a commit extracted into
	// another temporary directory is not compiled again.
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", versionControl, "-o", binary, "./cmd/rvw") //nolint:gosec // The path is a test directory.
	cmd.Dir = source
	cmd.Env = withoutVariables(os.Environ(), isGitVariable)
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
