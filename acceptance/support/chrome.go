//go:build darwin

package support

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

// defaultChrome is where macOS installs Google Chrome; RVW_TEST_CHROME overrides it.
const defaultChrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

// ViewWidth and ViewHeight are the viewport every tab gets, so the virtual lists lay out the same
// everywhere.
const (
	ViewWidth  = 1280
	ViewHeight = 900
)

// PageLimit bounds every wait on a page and every command to Chrome. It is shorter than the limit
// on a child process, so a stuck page fails with the page's own state.
const PageLimit = 10 * time.Second

var shared struct {
	chrome *Chrome
	err    error
	once   sync.Once
}

// SharedChrome returns the test binary's one Chrome, starting it on first use. Without Chrome the
// test is skipped locally and fails in CI, where the browser checks must run. A TestMain that runs
// tests using it calls StopSharedChrome after them.
func SharedChrome(t *testing.T) *Chrome {
	t.Helper()
	path := os.Getenv("RVW_TEST_CHROME")
	if path == "" {
		path = defaultChrome
	}
	if _, err := os.Stat(path); err != nil { //nolint:gosec // The path is the installed Chrome or the one the environment names.
		if os.Getenv("CI") == "true" {
			t.Fatalf("Chrome is required in CI for the browser tests: %v", err)
		}
		t.Skipf("the browser checks did not run: Chrome not found (%v); set RVW_TEST_CHROME", err)
	}
	shared.once.Do(func() { shared.chrome, shared.err = startChrome(path) })
	if shared.err != nil {
		t.Fatalf("start Chrome: %v", shared.err)
	}
	return shared.chrome
}

// StopSharedChrome ends the shared Chrome, if one started.
func StopSharedChrome() {
	if shared.chrome != nil {
		shared.chrome.close()
	}
}

type cdpError struct {
	Message string `json:"message"`
	Code    int    `json:"code"`
}

type cdpMessage struct {
	Error     *cdpError      `json:"error,omitzero"`
	Method    string         `json:"method,omitzero"`
	SessionID string         `json:"sessionId,omitzero"`
	Params    jsontext.Value `json:"params,omitzero"`
	Result    jsontext.Value `json:"result,omitzero"`
	ID        int64          `json:"id,omitzero"`
}

// Chrome is a headless Chrome driven over --remote-debugging-pipe: it reads commands on fd 3 and
// writes replies and events on fd 4, each a NUL-terminated JSON message. The pipe opens no port,
// and Chrome exits when it closes. It is safe for concurrent use.
type Chrome struct {
	deadErr  error
	cmd      *exec.Cmd
	stderr   *output
	in       *os.File
	pending  map[int64]chan cdpMessage
	sessions map[string]func(cdpMessage)
	dead     chan struct{} // closed when the reader stops
	dir      string
	version  string
	nextID   int64
	writeMu  sync.Mutex
	mu       sync.Mutex // guards nextID, pending, sessions and deadErr
}

func startChrome(path string) (*Chrome, error) {
	dir, err := os.MkdirTemp("", "rvw-chrome-")
	if err != nil {
		return nil, err
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(context.Background(), path, //nolint:gosec // The path is the installed Chrome or the one the environment names.
		"--headless",
		"--remote-debugging-pipe",
		"--user-data-dir="+dir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-sync",
		// Every window of the headless browser sits at the same place, so each new one covers the
		// earlier ones; Chrome would mark a covered window's pages hidden, throttling their timers
		// and stopping their frames, while the tests drive them.
		"--disable-backgrounding-occluded-windows",
		"--password-store=basic",
		"--use-mock-keychain",
		fmt.Sprintf("--window-size=%d,%d", ViewWidth, ViewHeight),
		"about:blank")
	// Chrome's own state stays in the temp directory, never in the user's Library.
	cmd.Env = append(os.Environ(), "HOME="+dir)
	cmd.ExtraFiles = []*os.File{inR, outW}
	c := &Chrome{
		cmd: cmd, dir: dir, stderr: &output{}, in: inW,
		pending: map[int64]chan cdpMessage{}, sessions: map[string]func(cdpMessage){}, dead: make(chan struct{}),
	}
	cmd.Stderr = c.stderr
	if err := cmd.Start(); err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	if err := errors.Join(inR.Close(), outW.Close()); err != nil {
		c.close()
		return nil, err
	}
	go c.read(outR)
	var v struct {
		Product string `json:"product"`
	}
	if err := c.call("", "Browser.getVersion", nil, &v); err != nil {
		c.close()
		return nil, fmt.Errorf("%w; Chrome stderr:\n%s", err, c.stderr)
	}
	c.version = v.Product
	return c, nil
}

func (c *Chrome) read(r io.Reader) {
	br := bufio.NewReaderSize(r, 1<<20)
	var err error
	for {
		var raw []byte
		raw, err = br.ReadBytes(0)
		if err != nil {
			break
		}
		var m cdpMessage
		if err = json.Unmarshal(raw[:len(raw)-1], &m); err != nil {
			break
		}
		c.mu.Lock()
		if m.ID != 0 {
			if ch, ok := c.pending[m.ID]; ok {
				delete(c.pending, m.ID)
				ch <- m
			}
		} else if fn := c.sessions[m.SessionID]; fn != nil {
			fn(m)
		}
		c.mu.Unlock()
	}
	c.mu.Lock()
	c.deadErr = fmt.Errorf("Chrome closed the pipe: %w", err)
	c.mu.Unlock()
	close(c.dead)
}

// call sends one command and decodes its result into out, when out is not nil.
func (c *Chrome) call(session, method string, params, out any) error {
	ch := make(chan cdpMessage, 1)
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	c.mu.Unlock()
	data, err := json.Marshal(struct {
		Params    any    `json:"params,omitzero"`
		Method    string `json:"method"`
		SessionID string `json:"sessionId,omitzero"`
		ID        int64  `json:"id"`
	}{Params: params, Method: method, SessionID: session, ID: id})
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	_, err = c.in.Write(append(data, 0))
	c.writeMu.Unlock()
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	timer := time.NewTimer(PageLimit)
	defer timer.Stop()
	select {
	case m := <-ch:
		if m.Error != nil {
			return fmt.Errorf("%s: %s (%d)", method, m.Error.Message, m.Error.Code)
		}
		if out != nil {
			return json.Unmarshal(m.Result, out)
		}
		return nil
	case <-c.dead:
		c.mu.Lock()
		defer c.mu.Unlock()
		return fmt.Errorf("%s: %w", method, c.deadErr)
	case <-timer.C:
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return fmt.Errorf("%s: no reply within %v", method, PageLimit)
	}
}

// close asks Chrome to exit by closing its command pipe, then kills it if it lingers.
func (c *Chrome) close() {
	_ = c.in.Close() //nolint:errcheck // A pipe that does not close leaves Chrome running, and the kill below ends it.
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		_ = c.cmd.Wait() //nolint:errcheck // Chrome's exit status says nothing about the tests.
	}()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		_ = c.cmd.Process.Kill() //nolint:errcheck // It fails only once Chrome has exited.
		<-exited
	}
	_ = os.RemoveAll(c.dir) //nolint:errcheck // A leftover directory in TMPDIR does not change a test's result.
}
