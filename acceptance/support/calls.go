//go:build darwin

package support

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// RecordCalls puts a program first in the PATH of the world's processes that only records its calls for
// Calls. It runs the program once and forgets that call: macOS checks a new executable at its first start,
// which can take longer than a whole scripted review, and a call that is still starting when the review's
// terminal closes would leave no record.
func (w *World) RecordCalls(name string) {
	w.t.Helper()
	w.FakeProgram(name, "#!/bin/sh\necho \"$*\" >>'"+w.callLog(name)+"'\n")
	ctx, cancel := context.WithTimeout(w.t.Context(), waitLimit)
	defer cancel()
	if out, err := exec.CommandContext(ctx, filepath.Join(w.programs, name)).CombinedOutput(); err != nil { //nolint:gosec // The world wrote the program.
		w.t.Fatalf("run the fake %s: %v: %s", name, err, out)
	}
	if err := os.Remove(w.callLog(name)); err != nil {
		w.t.Fatal(err)
	}
}

// Calls returns the arguments of each call to a program that RecordCalls set up, joined by spaces.
func (w *World) Calls(name string) []string {
	w.t.Helper()
	data, err := os.ReadFile(w.callLog(name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		w.t.Fatal(err)
	}
	calls := slices.Collect(strings.Lines(string(data)))
	for i, call := range calls {
		calls[i] = strings.TrimSuffix(call, "\n")
	}
	return calls
}

// WaitCall waits until the program that RecordCalls set up was called. It fails the test after 30 s.
func (w *World) WaitCall(name string) {
	w.t.Helper()
	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if len(w.Calls(name)) > 0 {
			return
		}
	}
	w.t.Fatalf("nothing called %s within %v", name, waitLimit)
}

func (w *World) callLog(name string) string { return filepath.Join(w.Root, name+"-calls") }
