//go:build darwin

// Package pane opens a terminal pane beside the one a program runs in. It knows the programs that can do so, Rex and
// herdr, and their command lines.
package pane

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// closeLimit bounds closing a pane whose command could not be started, also after ctx has ended.
const closeLimit = 2 * time.Second

// Host is the pane of Rex or herdr that a program runs in. Its zero value is not usable; Detect returns one.
type Host struct {
	program string
	pane    string
}

const (
	rex   = "rex"
	herdr = "herdr"
)

// Detect returns the innermost pane that the environment names, and false when it names none.
func Detect(getenv func(string) string) (Host, bool) {
	// herdr can run in a Rex pane and passes the Rex variables on; Rex cannot run in herdr.
	if id := getenv("HERDR_PANE_ID"); id != "" && getenv("HERDR_ENV") != "" {
		return Host{program: herdr, pane: id}, true
	}
	if id := getenv("REX_BLOCK"); id != "" {
		return Host{program: rex, pane: id}, true
	}
	return Host{}, false
}

// Open runs argv in a new pane to the right of h, in directory dir. The new pane takes half the width and closes
// when argv ends, and the focus stays where it is. Open returns when the host accepted the command, which does not
// show that argv started.
func (h Host) Open(ctx context.Context, dir string, argv []string) error {
	if h.program == herdr {
		return h.openHerdr(ctx, dir, argv)
	}
	args := []string{"split", "--block", h.pane, "--split=right", "--ratio=50", "--focus=false", "--cwd", dir, "--"}
	_, err := run(ctx, rex, append(args, argv...)...)
	return err
}

// openHerdr splits the pane, which starts a shell, and types argv into that shell.
func (h Host) openHerdr(ctx context.Context, dir string, argv []string) error {
	out, err := run(ctx, herdr, "pane", "split", h.pane, "--direction", "right", "--ratio", "0.5", "--cwd", dir, "--no-focus")
	if err != nil {
		return err
	}
	var reply struct {
		Result struct {
			Pane struct {
				ID string `json:"pane_id"`
			} `json:"pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &reply); err != nil {
		return fmt.Errorf("herdr pane split: read the reply: %w", err)
	}
	id := reply.Result.Pane.ID
	if id == "" {
		return errors.New("herdr pane split: the reply names no pane")
	}
	// exec makes the command take the place of the shell, so the pane closes with it.
	if _, err := run(ctx, herdr, "pane", "run", id, "exec "+quote(argv)); err != nil {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeLimit)
		defer cancel()
		_, closeErr := run(closing, herdr, "pane", "close", id)
		return errors.Join(err, closeErr)
	}
	return nil
}

// quote writes argv for a shell, each argument in single quotes.
func quote(argv []string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

func run(ctx context.Context, program string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, program, args...) //nolint:gosec // G204: program is rex or herdr, and no shell reads args
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// A killed command's children could hold its output pipes; do not wait on them.
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		what := program + " " + args[0]
		if detail := strings.TrimSpace(stderr.String() + stdout.String()); detail != "" {
			return nil, fmt.Errorf("%s: %w: %s", what, err, detail)
		}
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return stdout.Bytes(), nil
}
