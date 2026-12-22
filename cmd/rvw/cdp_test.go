//go:build darwin

package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

// page is one tab that shows a running rvw. Its methods end the test when the tab reports an
// error, with what the page and rvw showed.
type page struct {
	t    *testing.T
	tab  *support.Tab
	proc *proc // the rvw the page reviews, for failure reports
}

// openPage opens p's review URL in a fresh context and waits for the file tree.
func openPage(t *testing.T, p *proc) *page {
	t.Helper()
	return showReview(t, support.SharedChrome(t).OpenTab(t), p)
}

// openTab opens pg's review URL in a second tab of pg's context, as a human opening the URL again
// would: the tabs share the origin, so a BroadcastChannel reaches both.
func openTab(pg *page) *page {
	pg.t.Helper()
	other := showReview(pg.t, pg.tab.OpenSibling(pg.t), pg.proc)
	for _, p := range []*page{pg, other} {
		var state string
		p.eval(`document.visibilityState`, &state)
		if state != "visible" {
			p.fatalf("a page is %s after opening a second tab; every test page must stay visible", state)
		}
	}
	return other
}

func showReview(t *testing.T, tab *support.Tab, p *proc) *page {
	t.Helper()
	pg := &page{t: t, tab: tab, proc: p}
	pg.must(tab.Navigate(p.url))
	return pg
}

func (pg *page) must(err error) {
	pg.t.Helper()
	if err != nil {
		pg.fatalf("%v", err)
	}
}

// closeTab closes the tab as a human closing it would: the page runs its pagehide handlers.
func (pg *page) closeTab() {
	pg.t.Helper()
	pg.must(pg.tab.Close())
}

// reload loads the page again, as a human pressing reload would.
func (pg *page) reload() {
	pg.t.Helper()
	pg.must(pg.tab.Reload())
}

// noPageErrors fails the test if the page threw or logged an error.
func (pg *page) noPageErrors() {
	pg.t.Helper()
	if errs := pg.tab.Errors(); len(errs) > 0 {
		pg.t.Errorf("page errors:\n%s", strings.Join(errs, "\n"))
	}
}

func (pg *page) send(method string, params any) {
	pg.t.Helper()
	pg.must(pg.tab.Call(method, params, nil))
}

// eval evaluates a JavaScript expression in the page and decodes its value into out.
func (pg *page) eval(expr string, out any) {
	pg.t.Helper()
	pg.must(pg.tab.Eval(expr, out))
}

func (pg *page) text(expr string) string {
	pg.t.Helper()
	var s string
	pg.eval(expr, &s)
	return s
}

// waitTrue polls a boolean expression until it holds.
func (pg *page) waitTrue(what, expr string) {
	pg.t.Helper()
	pg.must(pg.tab.WaitTrue(what, expr))
}

// waitIdle waits until the page has no request in flight.
func (pg *page) waitIdle() {
	pg.t.Helper()
	pg.must(pg.tab.WaitIdle())
}

// fatalf ends the test with what the page shows, the server's session, and rvw's stderr.
func (pg *page) fatalf(format string, args ...any) {
	pg.t.Helper()
	session := "(rvw exited)"
	select {
	case <-pg.proc.done:
	default:
		status, data := pg.proc.do(http.MethodGet, "/api/session", "")
		session = fmt.Sprintf("(status %d)", status)
		if status == http.StatusOK {
			v := jsontext.Value(data)
			_ = v.Indent() // best effort: unindented JSON is still readable
			session = string(v)
		}
	}
	pg.t.Fatalf("%s\n%s\n--- session:\n%s\n--- rvw stderr:\n%s",
		fmt.Sprintf(format, args...), pg.tab.Report(), session, pg.proc.stderr)
}

func (pg *page) click(what, elementExpr string, modifiers int) {
	pg.t.Helper()
	pg.must(pg.tab.Click(what, elementExpr, modifiers))
}

// doubleClick double-clicks the element as click finds it: two presses with no wait between them.
func (pg *page) doubleClick(what, elementExpr string) {
	pg.t.Helper()
	x, y := pg.locate(what, elementExpr)
	pg.press1(x, y, 0, 1)
	pg.press1(x, y, 0, 2)
}

func (pg *page) press1(x, y float64, modifiers, count int) {
	pg.t.Helper()
	pg.must(pg.tab.Press(x, y, modifiers, count))
}

// locate finds the element a JavaScript expression yields, scrolls it into view and returns its
// centre.
func (pg *page) locate(what, elementExpr string) (x, y float64) {
	pg.t.Helper()
	x, y, err := pg.tab.Locate(what, elementExpr)
	pg.must(err)
	return x, y
}

func (pg *page) allowClipboard() {
	pg.t.Helper()
	pg.must(pg.tab.AllowClipboard("http://" + pg.proc.addr))
}

// clipboardText reads the clipboard's text through the page.
func (pg *page) clipboardText() string {
	pg.t.Helper()
	var r struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := pg.tab.Call("Runtime.evaluate", map[string]any{
		"expression": "navigator.clipboard.readText()", "awaitPromise": true, "returnByValue": true}, &r); err != nil {
		pg.fatalf("read the clipboard: %v", err)
	}
	if r.ExceptionDetails != nil {
		pg.fatalf("read the clipboard: %s", r.ExceptionDetails.Text)
	}
	return r.Result.Value
}

// press sends a key without text, such as Enter with ⌘ or Escape.
func (pg *page) press(key, code string, keyCode, modifiers int) {
	pg.t.Helper()
	pg.must(pg.tab.Key(key, code, keyCode, modifiers))
}

func (pg *page) cmdEnter() { pg.press("Enter", "Enter", 13, support.ModMeta) }

// typeKey sends a printable key, as the human typing one character would.
func (pg *page) typeKey(ch string) {
	pg.t.Helper()
	code := "Key" + strings.ToUpper(ch)
	pg.send("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": ch, "code": code, "text": ch})
	pg.send("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": ch, "code": code})
}

// insertText types text into the focused element.
func (pg *page) insertText(s string) {
	pg.t.Helper()
	pg.must(pg.tab.InsertText(s))
}

// selectAll selects the focused text field's content, so the next insertText replaces it.
func (pg *page) selectAll() {
	pg.t.Helper()
	pg.eval(`document.activeElement.select()`, nil)
}

// waitFocus waits until the element the expression yields has the focus.
func (pg *page) waitFocus(what, elementExpr string) {
	pg.t.Helper()
	pg.waitTrue(what+" focused", `(`+elementExpr+`) !== null && document.activeElement === (`+elementExpr+`)`)
}

// jsString quotes s as a JavaScript string literal.
func jsString(s string) string {
	data, err := json.Marshal(s)
	if err != nil {
		panic(err) // a Go string always marshals
	}
	return string(data)
}
