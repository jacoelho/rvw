// Package lsp asks a language's own language server about source: for the declarations of one text, or for
// what the names on a line of a project mean. The server starts in an empty directory and lives for one
// question. Only a question about names tells it where the project is. What it reads, writes, runs or
// fetches is up to the program the user installed and to the project's own configuration.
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
	// symbolsTimeout and namesTimeout bound one question, including the server's start. A question about names
	// waits for the server to load a project.
	symbolsTimeout = 10 * time.Second
	namesTimeout   = 2 * time.Minute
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
	project               string // the file that marks a project's directory
	args                  []string
	bareVariables         bool // a variable's range leaves out its statement, and imports are variables
	loneCR                bool // a CR without LF ends a line (LSP 3.17, Text Documents); the others count only LF
	reportsLoading        bool // it sends serverStatus, and its answers are incomplete until that is quiescent
}

// Name returns the name of the server's program.
func (s Server) Name() string { return s.name }

// For returns the server for a language, if rvw knows one.
func For(id language.ID) (Server, bool) {
	switch id {
	case language.Go:
		return Server{name: "gopls", args: []string{"serve"}, needs: "gopls", languageID: "go", extension: ".go", separator: ".", project: "go.mod"}, true
	case language.Rust:
		return Server{
			name: "rust-analyzer", needs: "rust-analyzer", languageID: "rust", extension: ".rs", separator: "::", project: "Cargo.toml",
			reportsLoading: true, initializationOptions: quietRust,
		}, true
	case language.TypeScript:
		return typeScript("typescript", ".ts"), true
	case language.TSX:
		return typeScript("typescriptreact", ".tsx"), true
	default:
		return Server{}, false
	}
}

// quietRust turns off what rust-analyzer builds or writes for a project: its build scripts and macros, its
// checks, and a missing Cargo.lock.
var quietRust = object{
	"cargo":       object{"buildScripts": disabled, "metadataExtraArgs": []string{"--locked"}},
	"checkOnSave": false,
	"procMacro":   disabled,
}

var disabled = object{"enable": false}

func typeScript(languageID, extension string) Server {
	// Without the tsserver setting automaticTypeAcquisition, tsc installs type definitions with npm (decision Q-79).
	options := object{"userPreferences": object{"tsserver": object{"automaticTypeAcquisition": object{"enabled": false}}}}
	return Server{
		name: "tsc", args: []string{"--lsp", "--stdio"}, needs: "tsc 7 or later",
		languageID: languageID, extension: extension, separator: ".", project: "tsconfig.json",
		initializationOptions: options, bareVariables: true, loneCR: true,
	}
}

// Symbols returns the declarations in data, which is source in the server's language. A server recovers from
// syntax errors, so broken source still has declarations.
func (s Server) Symbols(ctx context.Context, data []byte) ([]outline.Symbol, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("the file is not valid UTF-8")
	}
	var found answer
	err := s.ask(ctx, symbolsTimeout, func(c *conn, dir string) (err error) {
		found, err = s.documentSymbols(c, dir, data)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.symbols(data, found)
}

// ask runs the server for one question, which gets the empty directory that the server starts in.
func (s Server) ask(ctx context.Context, timeout time.Duration, question func(c *conn, dir string) error) (err error) {
	path, err := exec.LookPath(s.name)
	if err != nil {
		return fmt.Errorf("%s is not on PATH", s.needs)
	}
	dir, err := os.MkdirTemp("", "rvw-lsp-")
	if err != nil {
		return err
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
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", s.name, err)
	}
	c := newConn(in, out)
	err = question(c, dir)
	late := ctx.Err()
	cancel()
	waitErr := cmd.Wait()
	c.close()
	leftErr := endGroup(cmd.Process.Pid)
	// The server was killed, so its status says nothing. There is none when waiting itself failed.
	if cmd.ProcessState == nil {
		return fmt.Errorf("wait for %s: %w", s.name, waitErr)
	}
	if leftErr != nil {
		return fmt.Errorf("%s: %w", s.name, leftErr)
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(late, context.DeadlineExceeded):
		return fmt.Errorf("%s did not answer within %s", s.name, timeout)
	case late != nil:
		return late
	case errors.Is(err, errNotServer):
		if why, _, _ := strings.Cut(strings.TrimSpace(stderr.kept.String()), "\n"); why != "" {
			return fmt.Errorf("%s is not on PATH; the program found there says: %s", s.needs, strings.TrimSuffix(why, "."))
		}
		return fmt.Errorf("%s is not on PATH; the program found there does not speak the language server protocol", s.needs)
	default:
		return fmt.Errorf("%s: %w", s.name, err)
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
