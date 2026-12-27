// Package lsptest gives tests a stand-in language server or requires the installed one.
package lsptest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Install puts a program with the given name and bash script on a PATH that has no other language server.
func Install(t *testing.T, name, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/bash\n"+script), 0o700); err != nil { //nolint:gosec // The program must be executable.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
}

// Reply is the bash function that sends its argument as one message, for scripts that Replies cannot express.
const Reply = "reply() { printf 'Content-Length: %d\\r\\n\\r\\n%s' \"${#1}\" \"$1\"; }\n"

// Installed skips the test when the user's own program is missing, and fails it in CI.
func Installed(t *testing.T, program string) {
	t.Helper()
	if _, err := exec.LookPath(program); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
}

// Replies returns a script that answers initialize, and then gives each body, such as `"result":[]`, as the answer to
// the next request.
func Replies(bodies ...string) string {
	var script strings.Builder
	script.WriteString(Reply)
	for i, body := range append([]string{`"result":{"capabilities":{"positionEncoding":"utf-8"}}`}, bodies...) {
		fmt.Fprintf(&script, "reply '{\"id\":%d,%s}'\n", i+1, body)
	}
	script.WriteString("exec cat >/dev/null\n")
	return script.String()
}
