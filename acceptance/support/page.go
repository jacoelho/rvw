//go:build darwin

package support

import (
	"fmt"
	"testing"
)

// Page is the web UI of a running rvw in a tab of its own. Its methods end the test when the tab
// reports an error, with what the page and rvw showed.
type Page struct {
	t       *testing.T
	tab     *Tab
	process *Process
}

const (
	// settled holds once the line counts, and so the generated marks before them, have arrived and
	// the shown file is loaded; the file list then no longer regroups or re-renders on its own.
	settled = `(() => {
		const totals = document.querySelector(".top-totals")?.textContent ?? "";
		return totals.includes("+") && !totals.includes("…") && document.querySelector(".fh-path:not(.old)") !== null &&
			![...document.querySelectorAll(".d-note")].some((e) => e.textContent === "Loading…");
	})()`
	lineEditor = `document.querySelector(".d-editor textarea")`
)

// OpenPage opens the review in Chrome and waits until its file list has settled. It needs a changed
// file with line counts. Without Chrome it skips t, or fails it in CI.
func (p *Process) OpenPage(t *testing.T) *Page {
	t.Helper()
	page := &Page{t: t, tab: SharedChrome(t).OpenTab(t), process: p}
	page.must(page.tab.Navigate("http://" + p.Address + "/#token=" + p.Token))
	page.WaitSettled()
	return page
}

func (page *Page) must(err error) {
	page.t.Helper()
	if err != nil {
		page.t.Fatalf("%v\n%s\n--- rvw stderr:\n%s", err, page.tab.Report(), page.process.stderr)
	}
}

// WaitSettled waits until line counts and generated marks have arrived and the shown file is loaded.
func (page *Page) WaitSettled() {
	page.t.Helper()
	page.WaitTrue("line counts, generated marks and the shown file", settled)
}

// Eval evaluates a JavaScript expression in the page and decodes its value into out.
func (page *Page) Eval(expr string, out any) {
	page.t.Helper()
	page.must(page.tab.Eval(expr, out))
}

// WaitTrue polls a boolean JavaScript expression until it holds.
func (page *Page) WaitTrue(what, expr string) {
	page.t.Helper()
	page.must(page.tab.WaitTrue(what, expr))
}

// Click presses the mouse at the centre of the element a JavaScript expression yields.
func (page *Page) Click(what, elementExpr string) {
	page.t.Helper()
	page.must(page.tab.Click(what, elementExpr, 0))
}

// Reload loads the page again, as a human pressing reload would, and waits until it has settled.
func (page *Page) Reload() {
	page.t.Helper()
	page.must(page.tab.Reload())
	page.WaitSettled()
}

// RefreshReview presses Refresh in the header and waits until the page of the refreshed review has
// settled. The change under review must differ from the one shown.
func (page *Page) RefreshReview() {
	page.t.Helper()
	page.must(page.tab.AcrossReload(func() error {
		return page.tab.Click("Refresh", `document.querySelector("header .refresh-btn")`, 0)
	}))
	page.WaitSettled()
}

// OpenSearch opens the search palette with Command and K and waits until its input has the focus.
func (page *Page) OpenSearch() {
	page.t.Helper()
	page.must(page.tab.Key("k", "KeyK", 75, ModMeta))
	page.WaitTrue("the focused search input", `document.activeElement?.matches("dialog.palette[open] .pal-input") ?? false`)
}

// Search replaces the text of the open search palette with query.
func (page *Page) Search(query string) {
	page.t.Helper()
	page.Eval(`document.querySelector(".pal-input").select()`, nil)
	page.must(page.tab.InsertText(query))
}

// CommentOnLine saves a comment on a new-side line of the shown file, as a human would.
func (page *Page) CommentOnLine(line int, body string) {
	page.t.Helper()
	page.Click(fmt.Sprintf("new line %d", line), fmt.Sprintf(`document.querySelector('.d-ln[data-side="new"][data-line="%d"]')`, line))
	page.WaitTrue("the focused comment editor", lineEditor+` !== null && document.activeElement === `+lineEditor)
	page.must(page.tab.InsertText(body))
	page.must(page.tab.Key("Enter", "Enter", 13, ModMeta))
	page.WaitTrue("the saved comment", fmt.Sprintf(`[...document.querySelectorAll(".d-comment .c-body")].some((e) => e.textContent === %q)`, body))
	page.must(page.tab.WaitIdle())
}
