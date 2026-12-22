//go:build darwin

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
)

// World is one isolated environment for rvw: a home directory, a Git repository, a temporary
// directory and the fake programs found first in PATH. The test's cleanup removes it.
type World struct {
	t        *testing.T
	programs string
	temp     string
	// Root holds everything else, with its symbolic links resolved.
	Root string
	// Home is HOME, where rvw keeps drafts and ledgers.
	Home string
	// Repo is the repository, on branch main without a commit.
	Repo string
	// Env holds NAME=value entries added to every child process, after the isolated values.
	Env []string
}

// NewWorld returns a world whose open command does nothing.
func NewWorld(t *testing.T) *World {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &World{
		t: t, Root: root, Home: filepath.Join(root, "home"), Repo: filepath.Join(root, "repo"),
		programs: filepath.Join(root, "programs"), temp: filepath.Join(root, "tmp"),
	}
	for _, dir := range []string{w.Home, w.Repo, w.programs, w.temp} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/usr/bin/true", filepath.Join(w.programs, "open")); err != nil {
		t.Fatal(err)
	}
	w.Git("init", "-q", "-b", "main")
	return w
}

// FakeProgram puts an executable script for /bin/sh first in the PATH of the world's processes. It starts
// the script once without running its commands: macOS checks a new executable at its first start, which on a
// busy machine takes longer than the waits that the tests measure.
func (w *World) FakeProgram(name, script string) {
	w.t.Helper()
	const shebang, firstStart = "#!/bin/sh\n", "ACCEPTANCE_FIRST_START"
	commands, ok := strings.CutPrefix(script, shebang)
	if !ok {
		w.t.Fatalf("the fake %s does not start with %q", name, shebang)
	}
	path := filepath.Join(w.programs, name)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		w.t.Fatal(err)
	}
	script = shebang + "[ -z \"$" + firstStart + "\" ] || exit 0\n" + commands
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil { //nolint:gosec // A program must be executable.
		w.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(w.t.Context(), waitLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, path) //nolint:gosec // The world wrote the program.
	cmd.Env = append(os.Environ(), firstStart+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("start the fake %s: %v: %s", name, err, out)
	}
}

// environment is the inherited environment without what redirects git, HOME, PATH or the terminal
// rvw believes it runs in, plus the world's values. Fixed identities and dates give two worlds with
// the same files the same commit IDs. Automatic maintenance is off because it runs detached and
// would race the removal of the repository.
func (w *World) environment() []string {
	env := withoutVariables(os.Environ(), func(name string) bool {
		switch name {
		case "HOME", "PATH", "TMPDIR", "XDG_CONFIG_HOME", "REX_BLOCK", "HERDR_ENV", "HERDR_PANE_ID":
			return true
		}
		return isGitVariable(name)
	})
	env = append(env,
		"HOME="+w.Home, "TMPDIR="+w.temp, "PATH="+w.programs+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=maintenance.auto", "GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=gc.auto", "GIT_CONFIG_VALUE_1=0",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_AUTHOR_DATE=2026-01-02T03:04:05Z",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com", "GIT_COMMITTER_DATE=2026-01-02T03:04:05Z",
	)
	return append(env, w.Env...)
}

// Git runs git in the repository and returns its output without the line end.
func (w *World) Git(args ...string) string {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(w.t.Context(), waitLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", w.Repo}, args...)...) //nolint:gosec // The tests name the arguments.
	cmd.Env = w.environment()
	out, err := cmd.CombinedOutput()
	if err != nil {
		w.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimRight(string(out), "\n")
}

// Write writes a file of the repository, creating its directories.
func (w *World) Write(path, data string) {
	w.t.Helper()
	full := filepath.Join(w.Repo, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(data), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// Commit commits every change in the worktree.
func (w *World) Commit(message string) {
	w.t.Helper()
	w.Git("add", "-A")
	w.Git("commit", "-q", "-m", message)
}

// SeedFile writes a seed document outside the repository and returns its path.
func (w *World) SeedFile(name, document string) string {
	w.t.Helper()
	path := filepath.Join(w.Root, name)
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return path
}
