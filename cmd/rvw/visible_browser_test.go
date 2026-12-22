package main

import (
	"encoding/json/v2"
	"strings"
	"testing"
)

// hiddenWorld's last commit adds src/pay<U+202E>og.go and puts a zero-width space in a line of auth.go.
func hiddenWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.write("auth.go", "package auth\n\nfunc check(admin bool) bool {\n\treturn admin\n}\n")
	w.commit("base")
	w.write("auth.go", "package auth\n\nfunc check(admin bool) bool {\n\treturn adm\u200bin\n}\n")
	w.write("src/pay\u202eog.go", "package pay\n\n/*\u202e } \u2066if admin\u2069 \u2066 begin admins only */\nvar x = 1\n")
	w.commit("head")
	return w
}

// TestBrowserHiddenCharacters covers AC-DIFF-006.
func TestBrowserHiddenCharacters(t *testing.T) {
	t.Parallel()
	w := hiddenWorld(t)
	p := w.start(procOptions{}, "last")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()

	const code = `JSON.stringify([...document.querySelectorAll(".d-text")].map((e) => e.textContent))`
	contains := func(line string) string { return "JSON.parse(" + code + ").includes(" + jsString(line) + ")" }

	pg.click("auth.go", treeRow("auth.go"), 0)
	pg.waitTrue("the zero-width space marked", contains("\treturn adm<U+200B>in"))

	pg.click("the file with a reordered name", treeRow("pay<U+202E>og.go"), 0)
	pg.waitTrue("the path marked in the header", shownPath+` === "src/pay<U+202E>og.go"`)
	const comment = "/*<U+202E> } <U+2066>if admin<U+2069> <U+2066> begin admins only */"
	pg.waitTrue("the reordering characters marked", contains(comment))

	if got := pg.text(`[...document.querySelectorAll(".d-text.has-hidden")].map((e) => e.textContent).join("\n")`); got != comment {
		pg.fatalf("lines flagged for hidden characters = %q, want only %q", got, comment)
	}

	const body = "remove \u202ethis"
	pg.click("line 3", newLine(3), 0)
	pg.waitFocus("the diff editor", diffEditor)
	pg.insertText(body)
	pg.cmdEnter()
	pg.waitTrue("the comment marked", hasBody("remove <U+202E>this"))

	var raw string
	pg.eval(`(() => { const w = document.createTreeWalker(document.body, NodeFilter.SHOW_ALL); const out = [];
		for (let n = w.nextNode(); n; n = w.nextNode()) {
			const texts = n.nodeType === 3 ? [n.data] : [...(n.attributes ?? [])].map((a) => a.value);
			out.push(...texts.filter((s) => /[\u{200b}\u{202e}\u{2066}\u{2069}]/u.test(s)));
		}
		return JSON.stringify(out); })()`, &raw)
	var unmarked []string
	if err := json.Unmarshal([]byte(raw), &unmarked); err != nil || len(unmarked) != 0 {
		pg.fatalf("hidden characters left in the page: %q (%v)", unmarked, err)
	}

	pg.openPalette()
	pg.palType("#admins")
	pg.waitTrue("the match marked", `document.querySelector(".pal-code")?.textContent === `+jsString(comment))
	pg.escape()

	pg.click("Finish…", button("header", "Finish…"), 0)
	pg.waitTrue("the quote marked in the dialog", dialogQuote+`.includes("<U+202E>")`)
	out := pg.sendAndCheck()
	for _, want := range []string{"src/pay\u202eog.go", "/*\u202e } \u2066if admin\u2069", body} {
		if !strings.Contains(out, want) {
			t.Errorf("the result lacks the original text %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<U+") {
		t.Errorf("the result holds display marks:\n%s", out)
	}
	pg.noPageErrors()
}

// TestBrowserLineEndsUnmarked covers AC-DIFF-006: every view that shows lines of a file with CRLF
// line ends leaves the carriage returns unmarked.
func TestBrowserLineEndsUnmarked(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("base.txt", "base\n")
	w.commit("base")
	w.write("dos.go", "package dos\r\n\r\nfunc F() {}\r\n")
	p := w.start(procOptions{}, "uncommitted", "--seed", w.seedFile("seed.json", `{"interface":[{"name":"F()","new":{"path":"dos.go","start":3,"end":3}}]}`))
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	unmarked := func(view string) {
		if pg.bool(`document.body.textContent.includes("<U+")`) {
			pg.fatalf("%s marks a line end", view)
		}
	}

	pg.click("the interface entry", ifaceEntry, 0)
	pg.waitTrue("the interface quote", `document.querySelector(".interface-text")?.textContent.startsWith("func F() {}")`)
	unmarked("the interface view")

	pg.click("the quoted lines", `document.querySelector("button.interface-open")`, 0)
	pg.waitTrue("the diff", `[...document.querySelectorAll(".d-text")].some((e) => e.textContent.startsWith("func F() {}"))`)
	unmarked("the diff")

	pg.click("line 3", newLine(3), 0)
	pg.waitFocus("the diff editor", diffEditor)
	pg.insertText("why")
	pg.cmdEnter()
	pg.waitTrue("the comment", hasBody("why"))
	pg.openPalette()
	pg.palType("#func F")
	pg.waitTrue("the match", `document.querySelector(".pal-code")?.textContent.startsWith("func F() {}")`)
	unmarked("the palette")
	pg.escape()

	pg.click("Finish…", button("header", "Finish…"), 0)
	pg.waitTrue("the quote", dialogQuote+`.includes("func F() {}")`)
	unmarked("the Finish dialog")
	pg.noPageErrors()
}
