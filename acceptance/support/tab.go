//go:build darwin

package support

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Modifier bits of a mouse or key event.
const (
	ModAlt   = 1
	ModCtrl  = 2
	ModMeta  = 4
	ModShift = 8
)

// clickAttempts bounds Click's retries of a click that a re-render made land on an ancestor.
const clickAttempts = 3

const (
	paramContext   = "browserContextId"
	paramModifiers = "modifiers"
	paramType      = "type"
)

const pollInterval = 20 * time.Millisecond

// Tab is one tab of the shared Chrome. Its methods return what went wrong, so the caller can report
// it beside the state of the rvw the tab shows. A failed wait names what it waited for.
type Tab struct {
	chrome   *Chrome
	logf     func(format string, args ...any)
	inflight map[string]bool // request IDs the tab has sent and not yet seen end
	session  string
	target   string
	context  string
	errors   []string
	notes    []string // what Chrome reported that is no page error but explains a failure
	mu       sync.Mutex
}

// OpenTab opens a blank tab in a browser context of its own, so tests share no storage. The test's
// cleanup closes both.
func (c *Chrome) OpenTab(t *testing.T) *Tab {
	t.Helper()
	var created struct {
		BrowserContextID string `json:"browserContextId"`
	}
	if err := c.call("", "Target.createBrowserContext", map[string]any{"disposeOnDetach": true}, &created); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.call("", "Target.disposeBrowserContext", map[string]any{paramContext: created.BrowserContextID}, nil); err != nil {
			t.Logf("dispose the browser context: %v", err)
		}
	})
	return c.openTab(t, created.BrowserContextID)
}

// OpenSibling opens another blank tab in the tab's browser context, so the two share an origin's
// storage and broadcast channels. The test's cleanup closes it.
func (tab *Tab) OpenSibling(t *testing.T) *Tab {
	t.Helper()
	return tab.chrome.openTab(t, tab.context)
}

func (c *Chrome) openTab(t *testing.T, browserContext string) *Tab {
	t.Helper()
	var target struct {
		TargetID string `json:"targetId"`
	}
	// A tab of its own window: a second tab in the opener's window would hide the opener, whose
	// timers Chrome then throttles and which stops drawing frames and answering input.
	if err := c.call("", "Target.createTarget", map[string]any{"url": "about:blank", paramContext: browserContext, "newWindow": true}, &target); err != nil {
		t.Fatal(err)
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		t.Fatal(err)
	}
	tab := &Tab{chrome: c, logf: t.Logf, session: attached.SessionID, target: target.TargetID, context: browserContext, inflight: map[string]bool{}}
	c.mu.Lock()
	c.sessions[tab.session] = tab.event
	c.mu.Unlock()
	t.Cleanup(func() {
		_ = tab.Close() //nolint:errcheck // It fails when the test closed the tab itself.
		c.mu.Lock()
		delete(c.sessions, tab.session)
		c.mu.Unlock()
	})
	for _, method := range []string{"Runtime.enable", "Log.enable", "Page.enable", "Network.enable"} {
		if err := tab.Call(method, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := tab.Call("Emulation.setDeviceMetricsOverride", map[string]any{
		"width": ViewWidth, "height": ViewHeight, "deviceScaleFactor": 1, "mobile": false}, nil); err != nil {
		t.Fatal(err)
	}
	return tab
}

// Close closes the tab as a human closing it would: the page runs its pagehide handlers.
// Target.closeTarget and Page.close both did so in an experiment.
func (tab *Tab) Close() error {
	return tab.chrome.call("", "Target.closeTarget", map[string]any{"targetId": tab.target}, nil)
}

// Call sends one DevTools command to the tab and decodes its result into out, when out is not nil.
func (tab *Tab) Call(method string, params, out any) error {
	return tab.chrome.call(tab.session, method, params, out)
}

// Navigate loads url and waits for the review's file list.
func (tab *Tab) Navigate(url string) error {
	if err := tab.Call("Page.navigate", map[string]any{"url": url}, nil); err != nil {
		return err
	}
	return tab.WaitTrue("the file tree", `document.querySelector(".tree-row") !== null`)
}

// Reload loads the page again, as a human pressing reload would.
func (tab *Tab) Reload() error {
	return tab.AcrossReload(func() error { return tab.Call("Page.reload", nil, nil) })
}

// AcrossReload runs action, which makes the page load again, and waits for the file list of the
// loaded page.
func (tab *Tab) AcrossReload(action func() error) error {
	// The marker lives only in the old document, so the wait cannot pass before the next one loads.
	if err := tab.Eval(`window.rvwBeforeReload = true`, nil); err != nil {
		return err
	}
	if err := action(); err != nil {
		return err
	}
	return tab.WaitTrue("the reloaded file tree", `window.rvwBeforeReload === undefined && document.readyState === "complete" && document.querySelector(".tree-row") !== null`)
}

// event records what the page reports as an error. Failed requests are logged by the network
// layer and are expected where a test makes the server refuse or vanish; the UI reports those.
func (tab *Tab) event(m cdpMessage) {
	switch m.Method {
	case "Network.requestWillBeSent", "Network.loadingFinished", "Network.loadingFailed":
		tab.network(m)
	case "Page.backForwardCacheNotUsed":
		var e struct {
			Explanations []struct {
				Reason string `json:"reason"`
			} `json:"notRestoredExplanations"`
		}
		tab.decode(m, &e)
		reasons := make([]string, 0, len(e.Explanations))
		for _, x := range e.Explanations {
			reasons = append(reasons, x.Reason)
		}
		tab.mu.Lock()
		tab.notes = append(tab.notes, "back/forward cache not used: "+strings.Join(reasons, ", "))
		tab.mu.Unlock()
	case "Runtime.exceptionThrown":
		var e struct {
			ExceptionDetails exceptionDetails `json:"exceptionDetails"`
		}
		tab.decode(m, &e)
		tab.addError("exception: " + e.ExceptionDetails.String())
	case "Runtime.consoleAPICalled":
		var e struct {
			Type string `json:"type"`
			Args []struct {
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
		}
		tab.decode(m, &e)
		if e.Type == "error" || e.Type == "assert" {
			tab.addError(fmt.Sprintf("console.%s: %v", e.Type, e.Args))
		}
	case "Log.entryAdded":
		var e struct {
			Entry struct {
				Level  string `json:"level"`
				Source string `json:"source"`
				Text   string `json:"text"`
			} `json:"entry"`
		}
		tab.decode(m, &e)
		if e.Entry.Level == "error" && e.Entry.Source != "network" {
			tab.addError("log: " + e.Entry.Text)
		}
	}
}

func (tab *Tab) network(m cdpMessage) {
	var e struct {
		RequestID string `json:"requestId"`
	}
	tab.decode(m, &e)
	tab.mu.Lock()
	defer tab.mu.Unlock()
	if m.Method == "Network.requestWillBeSent" {
		tab.inflight[e.RequestID] = true
	} else {
		delete(tab.inflight, e.RequestID)
	}
}

func (tab *Tab) decode(m cdpMessage, out any) {
	if err := json.Unmarshal(m.Params, out); err != nil {
		tab.addError(fmt.Sprintf("undecodable event %s: %v", m.Method, err))
	}
}

func (tab *Tab) addError(message string) {
	tab.mu.Lock()
	defer tab.mu.Unlock()
	tab.errors = append(tab.errors, message)
}

// Errors returns what the page threw or logged as an error so far.
func (tab *Tab) Errors() []string {
	tab.mu.Lock()
	defer tab.mu.Unlock()
	return slices.Clone(tab.errors)
}

// Notes returns what Chrome reported so far that is no page error but explains a failure, such as
// why it did not restore a page from the back/forward cache.
func (tab *Tab) Notes() []string {
	tab.mu.Lock()
	defer tab.mu.Unlock()
	return slices.Clone(tab.notes)
}

// Report describes what the tab shows, for a failure message. What cannot be read is left empty.
func (tab *Tab) Report() string {
	var state, body string
	err := errors.Join(
		tab.Eval(`document.visibilityState + ", focus " + document.hasFocus()`, &state),
		tab.Eval(`document.body ? document.body.innerText.slice(0, 2000) : ""`, &body))
	if err != nil {
		state += fmt.Sprintf(" (unreadable: %v)", err)
	}
	return fmt.Sprintf("--- %s\n--- page state: %s\n--- page text:\n%s\n--- page errors:\n%s\n--- page notes:\n%s",
		tab.chrome.version, state, body, strings.Join(tab.Errors(), "\n"), strings.Join(tab.Notes(), "\n"))
}

type exceptionDetails struct {
	Text      string `json:"text"`
	Exception struct {
		Description string `json:"description"`
	} `json:"exception"`
}

func (d exceptionDetails) String() string { return d.Text + " " + d.Exception.Description }

// Eval evaluates a JavaScript expression in the page and decodes its value into out, when out is
// not nil.
func (tab *Tab) Eval(expr string, out any) error {
	var r struct {
		ExceptionDetails *exceptionDetails `json:"exceptionDetails"`
		Result           struct {
			Value jsontext.Value `json:"value"`
		} `json:"result"`
	}
	if err := tab.Call("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true}, &r); err != nil {
		return err
	}
	if r.ExceptionDetails != nil {
		return fmt.Errorf("evaluate %s: %s", expr, r.ExceptionDetails)
	}
	if out == nil || len(r.Result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(r.Result.Value, out)
}

// WaitTrue polls a boolean expression until it holds.
func (tab *Tab) WaitTrue(what, expr string) error {
	deadline := time.Now().Add(PageLimit)
	for {
		var ok bool
		err := tab.Eval(expr, &ok)
		if err == nil && ok {
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("waiting for %s: %w", what, err)
			}
			return fmt.Errorf("timed out waiting for %s", what)
		}
		time.Sleep(pollInterval)
	}
}

// WaitIdle waits until the page has no request in flight.
func (tab *Tab) WaitIdle() error {
	deadline := time.Now().Add(PageLimit)
	for {
		tab.mu.Lock()
		n := len(tab.inflight)
		tab.mu.Unlock()
		if n == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%d requests still in flight", n)
		}
		time.Sleep(pollInterval)
	}
}

// Click finds the element a JavaScript expression yields, scrolls it into view, and presses the
// mouse at its centre. The element is found again on every call, since rows re-render.
//
// A re-render between the press and the release replaces the pressed element, so the click lands
// on an ancestor of its replacement and no handler applies it. Click then finds the element and
// clicks again, at most clickAttempts times. A click that lands on the element, that a handler
// stops, or whose element is gone afterwards is not repeated, since it may have been applied.
func (tab *Tab) Click(what, elementExpr string, modifiers int) error {
	for range clickAttempts {
		x, y, err := tab.Locate(what, elementExpr)
		if err != nil {
			return err
		}
		if err := tab.Eval(`(() => {
			window.__rvwClickWatch?.abort();
			const watch = new AbortController();
			window.__rvwClickWatch = watch;
			window.__rvwClickMissed = false;
			addEventListener("click", (ev) => {
				watch.abort();
				const e = (`+elementExpr+`);
				window.__rvwClickMissed = e instanceof Element && ev.target instanceof Node && ev.target.isConnected &&
					ev.target !== e && ev.target.contains(e);
			}, { signal: watch.signal });
		})()`, nil); err != nil {
			return err
		}
		if err := tab.Press(x, y, modifiers, 1); err != nil {
			return err
		}
		var missed bool
		// A click that navigated or reloaded the page leaves nothing to read, and is not repeated.
		if err := tab.Eval(`window.__rvwClickMissed === true`, &missed); err != nil || !missed {
			return nil //nolint:nilerr // An unreadable page is one the click navigated away.
		}
		tab.logf("the click on %s landed on an ancestor of it after a re-render", what)
	}
	return fmt.Errorf("the click on %s landed on an ancestor %d times: the element kept re-rendering", what, clickAttempts)
}

// Press moves the mouse to (x, y), then presses and releases the left button there. count is 2 for
// the second press of a double click.
func (tab *Tab) Press(x, y float64, modifiers, count int) error {
	if err := tab.Call("Input.dispatchMouseEvent", map[string]any{paramType: "mouseMoved", "x": x, "y": y, paramModifiers: modifiers}, nil); err != nil {
		return err
	}
	for _, typ := range []string{"mousePressed", "mouseReleased"} {
		if err := tab.Call("Input.dispatchMouseEvent", map[string]any{paramType: typ, "x": x, "y": y, paramModifiers: modifiers,
			"button": "left", "clickCount": count}, nil); err != nil {
			return err
		}
	}
	return nil
}

// Locate finds the element a JavaScript expression yields, scrolls it into view and returns its
// centre.
func (tab *Tab) Locate(what, elementExpr string) (x, y float64, err error) {
	expr := `(() => { const e = (` + elementExpr + `);
		if (!(e instanceof Element)) return null;
		e.scrollIntoView({ block: "nearest" });
		const r = e.getBoundingClientRect();
		if (r.width === 0 || r.height === 0) return null;
		return { X: r.left + r.width / 2, Y: r.top + r.height / 2 }; })()`
	deadline := time.Now().Add(PageLimit)
	for {
		var at *struct{ X, Y float64 }
		err := tab.Eval(expr, &at)
		if err == nil && at != nil {
			return at.X, at.Y, nil
		}
		if time.Now().After(deadline) {
			return 0, 0, errors.Join(fmt.Errorf("could not find %s to click", what), err)
		}
		time.Sleep(pollInterval)
	}
}

// Key sends a key without text, such as Enter with Command or Escape.
func (tab *Tab) Key(key, code string, keyCode, modifiers int) error {
	for _, typ := range []string{"rawKeyDown", "keyUp"} {
		if err := tab.Call("Input.dispatchKeyEvent", map[string]any{
			paramType: typ, "key": key, "code": code, "windowsVirtualKeyCode": keyCode, paramModifiers: modifiers}, nil); err != nil {
			return err
		}
	}
	return nil
}

// InsertText types text into the focused element.
func (tab *Tab) InsertText(text string) error {
	return tab.Call("Input.insertText", map[string]any{"text": text}, nil)
}

// AllowClipboard lets the pages of origin in the tab's browser context write and read the clipboard
// as a focused page with the permission granted would; headless Chrome otherwise refuses both.
func (tab *Tab) AllowClipboard(origin string) error {
	if err := tab.chrome.call("", "Browser.grantPermissions", map[string]any{
		"permissions": []string{"clipboardReadWrite", "clipboardSanitizedWrite"},
		"origin":      origin,
		paramContext:  tab.context,
	}, nil); err != nil {
		return fmt.Errorf("grant clipboard permissions: %w", err)
	}
	return tab.Call("Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true}, nil)
}
