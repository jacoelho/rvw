//go:build darwin

package support

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// RecordCalls puts a program first in the PATH of the world's processes that only records its calls for
// Calls.
func (w *World) RecordCalls(name string) {
	w.t.Helper()
	w.FakeProgram(name, "#!/bin/sh\necho \"$*\" >>'"+w.callLog(name)+"'\n")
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
