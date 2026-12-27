// Package gittest gives the git processes of tests an environment that does not depend on the machine.
package gittest

import (
	"fmt"
	"os"
	"strings"
)

// Environ returns the variables, as NAME=value, that keep the user's Git configuration, ignore file and attributes
// file away from git and fix the author, the committer and the dates of commits.
func Environ() []string {
	return []string{
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		// Git reads the user's ignore and attributes files even without a global configuration file. rvw drops
		// GIT_CONFIG_COUNT, so core.excludesFile and core.attributesFile would not reach the git processes it starts.
		"XDG_CONFIG_HOME=/dev/null",
		// Automatic maintenance runs detached and would write into a repository that a test removes.
		"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=maintenance.auto", "GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=gc.auto", "GIT_CONFIG_VALUE_1=0",
		"GIT_AUTHOR_NAME=Test Author", "GIT_AUTHOR_EMAIL=author@example.com", "GIT_AUTHOR_DATE=2026-01-02T03:04:05Z",
		"GIT_COMMITTER_NAME=Test Committer", "GIT_COMMITTER_EMAIL=committer@example.com", "GIT_COMMITTER_DATE=2026-01-02T03:04:05Z",
	}
}

// Setenv replaces the process's GIT_ variables, such as an inherited GIT_DIR, with those of Environ, so that git
// processes started by the code under test have them too. It is for TestMain, because testing.T.Setenv forbids
// parallel tests.
func Setenv() error {
	for _, variable := range os.Environ() {
		if name, _, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "GIT_") {
			if err := os.Unsetenv(name); err != nil {
				return fmt.Errorf("unset %s: %w", name, err)
			}
		}
	}
	for _, variable := range Environ() {
		name, value, _ := strings.Cut(variable, "=")
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("set %s: %w", name, err)
		}
	}
	return nil
}
