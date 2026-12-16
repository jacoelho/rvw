package interfaces

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestOwnerLosesReaderBeforeStartup(t *testing.T) {
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := read.Close(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), self)
	cmd.Dir = dir
	cmd.Args = []string{ownerName(os.Getpid())}
	cmd.Stdout = write
	cmd.ExtraFiles = []*os.File{os.Stdin}
	err = cmd.Run()
	if closeErr := write.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	files, listErr := os.ReadDir(dir)
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != 1 || listErr != nil || len(files) > 0 {
		t.Fatalf("snapshot startup failed with %v, left %v, directory read error %v", err, files, listErr)
	}
}

func TestWorkerChecksCombinedExpansionPerSide(t *testing.T) {
	var in input
	a := module{Root: "a", Path: "example.com/" + strings.Repeat("x", 128<<10)}
	b := module{Root: "b", Failure: strings.Repeat("x", 128<<10)}
	for i := range 64 {
		a.Dirs = append(a.Dirs, len(in.Dirs))
		in.Dirs = append(in.Dirs, fmt.Sprintf("a/p%d", i))
		b.Dirs = append(b.Dirs, len(in.Dirs))
		in.Dirs = append(in.Dirs, fmt.Sprintf("b/p%d", i))
	}
	in.Old, in.New = []module{a}, []module{b}
	if !in.local() {
		t.Fatal("independent sides must have independent budgets")
	}
	in.New = append(in.New, a)
	if in.local() {
		t.Fatal("accepted more than 16 MiB of expanded paths and failures on one side")
	}
}

func TestRejectInvalidWorkerOwnership(t *testing.T) {
	for _, groups := range [][]module{
		{{Root: "../outside", Path: "m", Dirs: []int{0}}},
		{{Root: "b", Path: "m", Dirs: []int{0}}},
		{{Root: "a", Path: "m", Dirs: []int{-1}}},
		{{Root: "a", Path: "m", Dirs: []int{1}}},
		{{Root: "a", Path: "m", Dirs: []int{0}}, {Root: "", Path: "n", Dirs: []int{0}}},
	} {
		in := input{Dirs: []string{"a/p"}, New: groups}
		if in.local() {
			t.Errorf("accepted invalid directory ownership %+v", groups)
		}
	}
}
