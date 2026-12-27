// Package lsp asks a language's own language server for the declarations of one file. The
// server is told only the text it is given: it starts in an empty directory, without a workspace, and
// lives for one question. What else it reads, writes or fetches is up to the program the user installed.
package lsp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/outline"
)

const (
	// timeout bounds one question, including the server's start.
	timeout = 10 * time.Second
	// killDelay bounds the wait for the pipes of a killed server.
	killDelay = time.Second
	// maxStderr is how much of a server's error output is kept to explain a failure.
	maxStderr = 4 << 10
)

// Server is a language server that rvw expects on PATH, as it does git.
type Server struct {
	initializationOptions object
	name, needs           string
	languageID, extension string // for the one document that a server is given
	separator             string
	args                  []string
	bareVariables         bool // a variable's range leaves out its statement, and imports are variables
	loneCR                bool // a CR without LF ends a line (LSP 3.17, Text Documents); the others count only LF
}

// Name returns the name of the server's program.
func (s Server) Name() string { return s.name }

// For returns the server for a language, if rvw knows one.
func For(id language.ID) (Server, bool) {
	switch id {
	case language.Go:
		return Server{name: "gopls", args: []string{"serve"}, needs: "gopls", languageID: "go", extension: ".go", separator: "."}, true
	case language.Rust:
		return Server{name: "rust-analyzer", needs: "rust-analyzer", languageID: "rust", extension: ".rs", separator: "::"}, true
	case language.TypeScript:
		return typeScript("typescript", ".ts"), true
	case language.TSX:
		return typeScript("typescriptreact", ".tsx"), true
	default:
		return Server{}, false
	}
}

func typeScript(languageID, extension string) Server {
	// Declarations need no type definitions. Without the tsserver setting automaticTypeAcquisition, tsc
	// installs them with npm (decision Q-79).
	options := object{"userPreferences": object{"tsserver": object{"automaticTypeAcquisition": object{"enabled": false}}}}
	return Server{
		name: "tsc", args: []string{"--lsp", "--stdio"}, needs: "tsc 7 or later",
		languageID: languageID, extension: extension, separator: ".",
		initializationOptions: options, bareVariables: true, loneCR: true,
	}
}

// Symbols returns the declarations in data, which is source in the server's language. A server recovers from
// syntax errors, so broken source still has declarations.
func (s Server) Symbols(ctx context.Context, data []byte) ([]outline.Symbol, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("the file is not valid UTF-8")
	}
	path, err := exec.LookPath(s.name)
	if err != nil {
		return nil, fmt.Errorf("%s is not on PATH", s.needs)
	}
	found, err := s.ask(ctx, path, data)
	if err != nil {
		return nil, err
	}
	return s.symbols(data, found)
}

func (s Server) ask(ctx context.Context, path string, data []byte) (found answer, err error) {
	dir, err := os.MkdirTemp("", "rvw-lsp-")
	if err != nil {
		return answer{}, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, s.args...) //nolint:gosec // the server the user installed, by a fixed name
	cmd.Dir = dir
	cmd.Env = append(slices.DeleteFunc(cmd.Environ(), namesRepository), "RUSTUP_AUTO_INSTALL=0")
	// The server may start children of its own, so the whole group ends with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = killDelay
	stderr := &head{left: maxStderr}
	cmd.Stderr = stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return answer{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return answer{}, err
	}
	if err = cmd.Start(); err != nil {
		return answer{}, fmt.Errorf("start %s: %w", s.name, err)
	}
	found, err = s.documentSymbols(newConn(in, out), dir, data)
	late := ctx.Err()
	cancel()
	waitErr := cmd.Wait()
	leftErr := endGroup(cmd.Process.Pid)
	// The server was killed, so its status says nothing. There is none when waiting itself failed.
	if cmd.ProcessState == nil {
		return answer{}, fmt.Errorf("wait for %s: %w", s.name, waitErr)
	}
	if leftErr != nil {
		return answer{}, fmt.Errorf("%s: %w", s.name, leftErr)
	}
	switch {
	case err == nil:
		return found, nil
	case errors.Is(late, context.DeadlineExceeded):
		return answer{}, fmt.Errorf("%s did not answer within %s", s.name, timeout)
	case late != nil:
		return answer{}, late
	case errors.Is(err, errNotServer):
		if why, _, _ := strings.Cut(strings.TrimSpace(stderr.kept.String()), "\n"); why != "" {
			return answer{}, fmt.Errorf("%s is not on PATH; the program found there says: %s", s.needs, strings.TrimSuffix(why, "."))
		}
		return answer{}, fmt.Errorf("%s is not on PATH; the program found there does not speak the language server protocol", s.needs)
	default:
		return answer{}, fmt.Errorf("%s: %w", s.name, err)
	}
}

// namesRepository reports whether an environment entry can tell where the repository is.
func namesRepository(entry string) bool {
	return strings.HasPrefix(entry, "OLDPWD=") || strings.HasPrefix(entry, "GIT_")
}

// endGroup kills what is left of a killed server's process group: a child that the server was
// starting during the first kill can miss it.
func endGroup(id int) error {
	for end := time.Now().Add(killDelay); syscall.Kill(-id, syscall.SIGKILL) == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			return fmt.Errorf("process group %d did not end", id)
		}
	}
	return nil
}

// head keeps the first bytes written to it and takes the rest without keeping them.
type head struct {
	kept bytes.Buffer
	left int
}

func (h *head) Write(p []byte) (int, error) {
	n := min(len(p), h.left)
	h.left -= n
	h.kept.Write(p[:n])
	return len(p), nil
}
