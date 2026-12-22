//go:build darwin

package support

import (
	"errors"
	"fmt"
	"image/color"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

// The bytes a terminal sends for keys that have no character of their own.
const (
	KeyUp     = "\x1b[A"
	KeyDown   = "\x1b[B"
	KeyEnter  = "\r"
	KeyEscape = "\x1b"
	KeyTab    = "\t"
	KeyEnd    = "\x1b[F"
	KeyCtrlC  = "\x03"
	KeyCtrlS  = "\x13"
)

// TerminalOptions describe the terminal a program starts on.
type TerminalOptions struct {
	// Background is the colour the terminal reports as its background; nil is black.
	Background color.Color
	// Columns and Rows are the size; zero is 120 columns and 40 rows.
	Columns, Rows int
}

// Terminal is a program on a pseudo-terminal of its own, with an emulator that draws what the program
// writes and answers its queries. The program leads a session whose controlling terminal it is.
type Terminal struct {
	t        *testing.T
	cmd      *exec.Cmd
	device   *os.File
	emulator *cvt.Emulator
	raw      *output
	ended    chan struct{}
	drained  chan struct{}
	shown    Screen
	// drawing guards the emulator. A reply that the program does not read can hold it, so waits use
	// showing alone and stay bounded.
	drawing sync.Mutex
	showing sync.Mutex
	// frameOpen is set between the start and the end of a synchronized update.
	frameOpen bool
}

// StartTerminal runs program in the world's repository on a new terminal. TERM is xterm-256color with
// true colour, whatever terminal the tests run in; World.Env can change that. A program still running
// when the test ends is killed.
func (w *World) StartTerminal(options TerminalOptions, program string, args ...string) *Terminal {
	w.t.Helper()
	columns, rows := options.Columns, options.Rows
	if columns == 0 {
		columns = 120
	}
	if rows == 0 {
		rows = 40
	}
	term := &Terminal{
		t: w.t, raw: &output{}, emulator: cvt.NewEmulator(columns, rows),
		ended: make(chan struct{}), drained: make(chan struct{}),
	}
	term.emulator.SetDefaultBackgroundColor(options.Background)
	term.answerQueries()
	term.publish()

	term.cmd = exec.CommandContext(w.t.Context(), program, args...) //nolint:gosec // The tests name the program and its arguments.
	term.cmd.Dir, term.cmd.Env = w.Repo, w.terminalEnvironment()
	device, err := pty.StartWithSize(term.cmd, &pty.Winsize{Cols: cells(columns), Rows: cells(rows)})
	if err != nil {
		w.t.Fatal(err)
	}
	if term.device, err = interruptible(device); err != nil {
		w.t.Fatal(err)
	}
	go term.reply()
	go term.draw()
	go func() {
		defer close(term.ended)
		if err := term.cmd.Wait(); err != nil {
			if _, exited := errors.AsType[*exec.ExitError](err); !exited {
				w.t.Errorf("wait for %s: %v", program, err)
			}
		}
	}()
	w.t.Cleanup(func() {
		<-term.ended
		term.Close()
		<-term.drained
		if err := term.emulator.Close(); err != nil {
			w.t.Error(err)
		}
	})
	return term
}

func (w *World) terminalEnvironment() []string {
	env := withoutVariables(w.environment(), func(name string) bool {
		switch name {
		case "TERM", "COLORTERM", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "TERM_PROGRAM", "TERM_PROGRAM_VERSION",
			"SSH_TTY", "TMUX", "STY", "COLUMNS", "LINES":
			return true
		}
		return false
	})
	return append(append(env, "TERM=xterm-256color", "COLORTERM=truecolor"), w.Env...)
}

func cells(n int) uint16 {
	return uint16(n) //nolint:gosec // The tests choose terminal sizes far below the limit.
}

// interruptible returns device opened so that closing it ends a pending read. The pty package opens it
// in blocking mode, where Close waits for the read instead.
func interruptible(device *os.File) (*os.File, error) {
	fd, err := syscall.Dup(int(device.Fd()))
	if err != nil {
		return nil, err
	}
	syscall.CloseOnExec(fd)
	if err := syscall.SetNonblock(fd, true); err != nil {
		return nil, err
	}
	if err := device.Close(); err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), device.Name()), nil
}

// answerQueries adds what the emulator leaves unanswered: the Kitty keyboard query, to which it reports
// that no enhancement is active because Send writes the plain encodings, and support for synchronized
// updates, which lets Screen show finished frames only.
func (term *Terminal) answerQueries() {
	term.emulator.RegisterCsiHandler(ansi.Command('?', 0, 'u'), func(ansi.Params) bool {
		term.answer("\x1b[?0u")
		return true
	})
	term.emulator.RegisterCsiHandler(ansi.Command('?', '$', 'p'), func(params ansi.Params) bool {
		if mode, _, ok := params.Param(0, 0); !ok || ansi.DECMode(mode) != ansi.ModeSynchronizedOutput {
			return false
		}
		setting := ansi.ModeReset
		if term.frameOpen {
			setting = ansi.ModeSet
		}
		term.answer(ansi.ReportMode(ansi.ModeSynchronizedOutput, setting))
		return true
	})
	term.emulator.SetCallbacks(cvt.Callbacks{
		EnableMode:  func(mode ansi.Mode) { term.synchronize(mode, true) },
		DisableMode: func(mode ansi.Mode) { term.synchronize(mode, false) },
	})
}

func (term *Terminal) synchronize(mode ansi.Mode, open bool) {
	if mode == ansi.ModeSynchronizedOutput {
		term.frameOpen = open
	}
}

func (term *Terminal) answer(reply string) {
	if _, err := io.WriteString(term.emulator.InputPipe(), reply); err != nil {
		term.t.Errorf("answer the program's query: %v", err)
	}
}

// reply passes the emulator's answers to the program. It reads on after the program is gone, because an
// answer nobody reads blocks the emulator.
func (term *Terminal) reply() {
	buffer := make([]byte, 4096)
	for {
		n, err := term.emulator.Read(buffer)
		if err != nil {
			return
		}
		if _, err := term.device.Write(buffer[:n]); err != nil {
			continue
		}
	}
}

func (term *Terminal) draw() {
	defer close(term.drained)
	buffer := make([]byte, 64<<10)
	for {
		n, err := term.device.Read(buffer)
		if n > 0 {
			term.write(buffer[:n])
		}
		if err != nil {
			term.drawing.Lock()
			term.publish()
			term.drawing.Unlock()
			return
		}
	}
}

func (term *Terminal) write(data []byte) {
	term.drawing.Lock()
	defer term.drawing.Unlock()
	if _, err := term.raw.Write(data); err != nil {
		term.t.Errorf("keep the program's output: %v", err)
	}
	if _, err := term.emulator.Write(data); err != nil {
		term.t.Errorf("draw the program's output: %v", err)
	}
	if !term.frameOpen {
		term.publish()
	}
}

func (term *Terminal) publish() {
	screen := snapshot(term.emulator)
	term.showing.Lock()
	defer term.showing.Unlock()
	term.shown = screen
}

// Send writes text to the program as the terminal does when a person types it. The Key constants name the
// keys without a character; any other bytes, such as a mouse report, go through unchanged. Wait for the
// effect of KeyEscape before the next key: a program reads both together as one key with Alt.
func (term *Terminal) Send(text string) {
	term.t.Helper()
	if _, err := io.WriteString(term.device, text); err != nil {
		term.t.Fatalf("send %q: %v; %s", text, err, term.report())
	}
}

// Resize changes the size of the terminal, which signals the program.
func (term *Terminal) Resize(columns, rows int) {
	term.t.Helper()
	term.drawing.Lock()
	defer term.drawing.Unlock()
	term.emulator.Resize(columns, rows)
	term.publish()
	if err := pty.Setsize(term.device, &pty.Winsize{Cols: cells(columns), Rows: cells(rows)}); err != nil {
		term.t.Fatal(err)
	}
}

// Screen returns what the terminal shows now. While the program is inside a synchronized update, it is
// the screen from before the update.
func (term *Terminal) Screen() Screen {
	term.showing.Lock()
	defer term.showing.Unlock()
	return term.shown
}

// WaitFor waits until the screen meets condition and returns that screen. It fails the test, with what it
// waited for and the last screen, after 30 s or when the program has ended without it.
func (term *Terminal) WaitFor(what string, condition func(Screen) bool) Screen {
	term.t.Helper()
	deadline := time.NewTimer(waitLimit)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		final := !term.Running()
		if final {
			term.waitDrained()
		}
		if screen := term.Screen(); condition(screen) {
			return screen
		}
		if final {
			term.t.Fatalf("the program ended before the terminal showed %s; %s", what, term.report())
		}
		select {
		case <-term.ended:
		case <-deadline.C:
			term.t.Fatalf("the terminal did not show %s within %v; %s", what, waitLimit, term.report())
		case <-tick.C:
		}
	}
}

// Raw returns every byte the program has written to the terminal.
func (term *Terminal) Raw() string { return term.raw.String() }

// Running reports whether the program has not ended.
func (term *Terminal) Running() bool {
	select {
	case <-term.ended:
		return false
	default:
		return true
	}
}

// WaitExit waits for the program to end and returns its exit status, -1 when a signal ended it. The
// screen and the raw output are then complete.
func (term *Terminal) WaitExit() int {
	term.t.Helper()
	select {
	case <-term.ended:
	case <-time.After(waitLimit):
		term.t.Fatalf("the program did not end within %v; %s", waitLimit, term.report())
	}
	term.waitDrained()
	return term.cmd.ProcessState.ExitCode()
}

func (term *Terminal) waitDrained() {
	term.t.Helper()
	select {
	case <-term.drained:
	case <-time.After(waitLimit):
		term.t.Fatalf("the terminal stayed in use for %v after its program ended; %s", waitLimit, term.report())
	}
}

// Kill ends the program with SIGKILL, so it cannot restore the terminal or say goodbye.
func (term *Terminal) Kill() {
	term.t.Helper()
	if err := term.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		term.t.Fatal(err)
	}
}

// Close closes the terminal as closing its window does: the program gets a hangup.
func (term *Terminal) Close() {
	term.t.Helper()
	if err := term.device.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		term.t.Fatal(err)
	}
}

func (term *Terminal) report() string {
	screen := term.Screen()
	raw := term.Raw()
	return fmt.Sprintf("screen:\n%s\nend of the raw output: %q", screen, raw[max(0, len(raw)-600):])
}
