//go:build darwin

package pane_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/pane"
)

func detect(t *testing.T, env map[string]string) pane.Host {
	t.Helper()
	host, ok := pane.Detect(func(name string) string { return env[name] })
	if !ok {
		t.Fatalf("no host for %v", env)
	}
	return host
}

// fakes puts programs on PATH that append their arguments to a log, one per line, then run script. It returns a
// function that reads the log.
func fakes(t *testing.T, script string) func() []string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	for _, program := range []string{"rex", "herdr"} {
		body := "#!/bin/sh\nprintf '%s\\n' " + program + " \"$@\" >>'" + log + "'\n" + script + "\n"
		if err := os.WriteFile(filepath.Join(dir, program), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return func() []string {
		data, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
}

func TestNoHostWithoutItsVariables(t *testing.T) {
	t.Parallel()
	for _, env := range []map[string]string{{}, {"HERDR_ENV": "1"}, {"HERDR_PANE_ID": "w1:p1"}, {"REX_SERVER": "unix:///x"}} {
		if host, ok := pane.Detect(func(name string) string { return env[name] }); ok {
			t.Errorf("Detect with %v = %v, want none", env, host)
		}
	}
}

func TestRexFailureCarriesItsMessage(t *testing.T) {
	fakes(t, "echo 'no such block' >&2; exit 1")
	err := detect(t, map[string]string{"REX_BLOCK": "b7"}).Open(t.Context(), t.TempDir(), []string{"rvw"})
	if err == nil || !strings.Contains(err.Error(), "no such block") {
		t.Errorf("Open = %v, want the message of rex", err)
	}
}

func TestHerdrPaneIsClosedWhenItsCommandCannotRun(t *testing.T) {
	calls := fakes(t, `case "$2" in
split) echo '{"id":"cli:pane:split","result":{"pane":{"pane_id":"w1:p9","focused":false}}}' ;;
run) echo 'line too long' >&2; exit 1 ;;
esac`)
	err := detect(t, map[string]string{"HERDR_ENV": "1", "HERDR_PANE_ID": "w1:p1"}).Open(t.Context(), t.TempDir(), []string{"rvw"})
	if err == nil || !strings.Contains(err.Error(), "line too long") {
		t.Errorf("Open = %v, want the message of herdr", err)
	}
	if got := calls(); !slices.Equal(got[len(got)-4:], []string{"herdr", "pane", "close", "w1:p9"}) {
		t.Errorf("calls = %q, want the new pane to be closed last", got)
	}
}

func TestHerdrCommandSurvivesTheShell(t *testing.T) {
	calls := fakes(t, `echo '{"result":{"pane":{"pane_id":"w1:p9"}}}'`)
	argv := []string{"printf", "[%s]", "it's $HOME", "", "a  b", "`x`"}
	if err := detect(t, map[string]string{"HERDR_ENV": "1", "HERDR_PANE_ID": "w1:p1"}).Open(t.Context(), t.TempDir(), argv); err != nil {
		t.Fatal(err)
	}
	got := calls()
	out, err := exec.CommandContext(t.Context(), "/bin/sh", "-c", got[len(got)-1]).Output()
	if want := "[it's $HOME][][a  b][`x`]"; err != nil || string(out) != want {
		t.Errorf("the shell command %q printed %q, %v; want %q", got[len(got)-1], out, err, want)
	}
}

func TestHerdrReplyWithoutAPaneIsAnError(t *testing.T) {
	for _, reply := range []string{`{"result":{}}`, "not JSON", ""} {
		fakes(t, "echo '"+reply+"'")
		if err := detect(t, map[string]string{"HERDR_ENV": "1", "HERDR_PANE_ID": "w1:p1"}).Open(t.Context(), t.TempDir(), []string{"rvw"}); err == nil {
			t.Errorf("Open accepted the reply %q", reply)
		}
	}
}
