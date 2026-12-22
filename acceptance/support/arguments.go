//go:build darwin

package support

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// RecordArguments puts a program first in the PATH of the world's processes that records the arguments of
// each call for Arguments and then runs script, the lines of a shell script that sees the same arguments.
func (w *World) RecordArguments(name, script string) {
	w.t.Helper()
	w.FakeProgram(name, "#!/bin/sh\nprintf '%s\\0' \"$#\" \"$@\" >>'"+w.argumentLog(name)+"'\n"+script+"\n")
}

// Arguments returns the arguments of each call to a program that RecordArguments set up, oldest first.
func (w *World) Arguments(name string) [][]string {
	w.t.Helper()
	data, err := os.ReadFile(w.argumentLog(name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		w.t.Fatal(err)
	}
	fields := strings.Split(string(data), "\x00")
	fields = fields[:len(fields)-1]
	var calls [][]string
	for len(fields) > 0 {
		count, err := strconv.Atoi(fields[0])
		if err != nil {
			w.t.Fatalf("the record of %s holds %q where a number of arguments belongs", name, fields[0])
		}
		if len(fields) <= count {
			break
		}
		calls = append(calls, fields[1:count+1])
		fields = fields[count+1:]
	}
	return calls
}

// WaitArguments waits until a program that RecordArguments set up was called with arguments that start with
// command, and returns the arguments of the first such call. It fails the test after 30 s.
func (w *World) WaitArguments(name string, command ...string) []string {
	w.t.Helper()
	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for _, call := range w.Arguments(name) {
			if len(call) >= len(command) && slices.Equal(call[:len(command)], command) {
				return call
			}
		}
	}
	w.t.Fatalf("nothing called %s %s within %v; its calls: %q", name, strings.Join(command, " "), waitLimit, w.Arguments(name))
	return nil
}

func (w *World) argumentLog(name string) string { return filepath.Join(w.Root, name+"-arguments") }
