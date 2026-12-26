//go:build darwin

package main

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jacoelho/rvw/acceptance/support"
)

func terminalWorld(t *testing.T) *support.World {
	t.Helper()
	w := support.NewWorld(t)
	w.Write("kettle.txt", "water\n")
	w.Commit("base")
	w.Write("kettle.txt", "tea\n")
	w.Commit("change")
	return w
}

const waitsForAttach = "the review waits: run rvw attach"

func checkNoTerminalUI(t *testing.T, terminal *support.Terminal) {
	t.Helper()
	if terminal.Screen().Alternate {
		t.Errorf("the terminal UI runs:\n%s", terminal.Screen())
	}
}

func waitForUI(terminal *support.Terminal) {
	terminal.WaitFor("the terminal UI", func(s support.Screen) bool { return s.Alternate && s.Contains("kettle.txt") })
}

func TestTerminalThatCannotDrawIsToldToAttach(t *testing.T) {
	t.Parallel()
	w := terminalWorld(t)
	w.Env = []string{"TERM=dumb"}
	terminal := w.StartTerminal(support.TerminalOptions{}, rvwBin, "last")
	terminal.WaitFor("how to open the review", func(s support.Screen) bool { return s.Contains(waitsForAttach) })
	checkNoTerminalUI(t, terminal)
}

func TestBackgroundJobIsToldToAttach(t *testing.T) {
	t.Parallel()
	w := terminalWorld(t)
	const script = `set -m; "$0" last & while [ ! -e stop ]; do sleep 0.05; done; kill $!; wait`
	terminal := w.StartTerminal(support.TerminalOptions{}, "/bin/sh", "-c", script, rvwBin)
	// A cleanup would be too late: the end of the test's context kills the shell, and the job would stay.
	defer func() {
		w.Write("stop", "")
		terminal.WaitExit()
	}()
	terminal.WaitFor("how to open the review", func(s support.Screen) bool { return s.Contains(waitsForAttach) })
	checkNoTerminalUI(t, terminal)
}

func TestQuittingTheTerminalUIEndsTheReviewItStarted(t *testing.T) {
	t.Parallel()
	w := terminalWorld(t)
	terminal := w.StartTerminal(support.TerminalOptions{}, rvwBin, "last")
	waitForUI(terminal)
	terminal.Send("q")
	terminal.WaitFor("a question", func(s support.Screen) bool { return s.Contains("Quit") })
	terminal.Send("y")
	terminal.WaitFor("why rvw still runs", func(s support.Screen) bool {
		return !s.Alternate && s.Contains("rvw ends in 10 seconds")
	})
	if code := terminal.WaitExit(); code != exitClosed {
		t.Errorf("exit %d, want %d", code, exitClosed)
	}
}

func TestWithoutTheTerminalUITheReviewSaysWhetherItWaits(t *testing.T) {
	t.Parallel()
	connected := make(chan struct{})
	close(connected)
	for name, tc := range map[string]struct {
		attached <-chan struct{}
		want     string
	}{
		"no terminal UI connected": {make(chan struct{}), waitsForAttach},
		"one connected before":     {connected, "rvw ends in 10 seconds"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var notes bytes.Buffer
			o := opener{msg: slog.New(slog.NewTextHandler(&notes, nil)), attached: tc.attached}
			o.sayNext()
			if !strings.Contains(notes.String(), tc.want) {
				t.Errorf("rvw says %q, want %q", notes.String(), tc.want)
			}
		})
	}
}

func TestSignalGivesTheTerminalBack(t *testing.T) {
	t.Parallel()
	w := terminalWorld(t)
	const script = `(while [ ! -e stop ]; do sleep 0.05; done; kill -TERM $$) & exec "$0" last`
	terminal := w.StartTerminal(support.TerminalOptions{}, "/bin/sh", "-c", script, rvwBin)
	waitForUI(terminal)
	w.Write("stop", "")
	if code := terminal.WaitExit(); code != exitSIGTERM {
		t.Errorf("exit %d, want %d", code, exitSIGTERM)
	}
	screen := terminal.Screen()
	if screen.Alternate || !screen.CursorVisible {
		t.Errorf("the terminal was not restored: alternate %v, cursor visible %v", screen.Alternate, screen.CursorVisible)
	}
	if !strings.Contains(screen.String(), "the draft is kept") {
		t.Errorf("the terminal does not say that the draft is kept:\n%s", screen)
	}
}

func TestAttachToAnUnknownReviewNamesIt(t *testing.T) {
	t.Parallel()
	w := terminalWorld(t)
	w.Start(rvwBin, "last")
	terminal := w.StartTerminal(support.TerminalOptions{}, rvwBin, "attach", "NOSUCHID")
	if code := terminal.WaitExit(); code != exitFailure {
		t.Errorf("exit %d, want %d", code, exitFailure)
	}
	if !terminal.Screen().Contains("NOSUCHID") {
		t.Errorf("the terminal does not name the ID:\n%s", terminal.Screen())
	}
}

func TestAttachWarnsWhenAChangeMayNotBeSaved(t *testing.T) {
	t.Parallel()
	w := terminalWorld(t)
	server := w.Start(rvwBin, "last")
	terminal := w.StartTerminal(support.TerminalOptions{}, rvwBin, "attach")
	terminal.WaitFor("the diff", func(s support.Screen) bool { return s.Contains("tea") })
	server.Signal(syscall.SIGSTOP)
	terminal.Send("vq")
	terminal.WaitFor("a question", func(s support.Screen) bool { return s.Contains("Quit") })
	terminal.Send("y")
	if code := terminal.WaitExit(); code != exitOK {
		t.Errorf("exit %d, want %d", code, exitOK)
	}
	if screen := terminal.Screen(); !screen.Contains("may not be saved") || strings.Contains(screen.String(), server.Token) {
		t.Errorf("want a warning about the change, without the session token:\n%s", screen)
	}
}

func TestDraftIsKeptUntilTheReviewIsPrinted(t *testing.T) {
	t.Parallel()
	w := terminalWorld(t)
	drafts := func() []string {
		names, err := filepath.Glob(filepath.Join(w.Home, "Library/Application Support/rvw/drafts/*.json"))
		if err != nil {
			t.Fatal(err)
		}
		return names
	}
	terminal := w.StartTerminal(support.TerminalOptions{}, rvwBin, "last")
	terminal.WaitFor("the diff", func(s support.Screen) bool { return s.Contains("tea") })
	terminal.Send(support.KeyTab + "C")
	terminal.WaitFor("the editor", func(s support.Screen) bool { return s.Contains("New comment") })
	terminal.Send("precious" + support.KeyCtrlS)
	terminal.WaitFor("the saved comment", func(s support.Screen) bool { return s.Contains("1 comment") })
	terminal.Send(support.KeyCtrlS)
	terminal.WaitFor("the Finish screen", func(s support.Screen) bool { return s.Contains("Finish review") })
	if len(drafts()) != 1 {
		t.Fatalf("drafts before the review is sent: %q, want one", drafts())
	}
	terminal.Send(support.KeyCtrlS)
	for terminal.Running() && len(drafts()) == 1 {
		time.Sleep(time.Millisecond)
	}
	terminal.Kill()
	terminal.WaitExit()
	if len(drafts()) != 0 {
		t.Errorf("a sent review leaves the draft %q", drafts())
	}
	if _, printed, _ := strings.Cut(terminal.Raw(), "\x1b[?1049l"); !strings.Contains(printed, "precious") {
		t.Error("the draft is gone and the review was not printed")
	}
}

func TestHeldWritesArriveInOrderAtRelease(t *testing.T) {
	t.Parallel()
	out := &strings.Builder{}
	h := &held{w: out, limit: 8}
	write := func(s string) {
		if n, err := h.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	write("1\n")
	h.hold()
	write("2\n")
	write("too long\n")
	write("3\n")
	if got := out.String(); got != "1\n" {
		t.Errorf("while held, %q was written", got)
	}
	if err := h.release(); err != nil {
		t.Fatal(err)
	}
	write("4\n")
	if got, want := out.String(), "1\n2\n3\n1 more messages were dropped\n4\n"; got != want {
		t.Errorf("written %q, want %q", got, want)
	}
}
