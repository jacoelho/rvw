//go:build darwin

package support

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func (w *World) callLog(name string) string { return filepath.Join(w.Root, name+"-calls") }
