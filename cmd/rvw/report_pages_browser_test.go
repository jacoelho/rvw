//go:build darwin

package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestBrowserInterfacePages(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("go.mod", "module example.com/review\n\ngo 1.22\n")
	var before strings.Builder
	before.WriteString("package review\n")
	for i := range 125 {
		fmt.Fprintf(&before, "func F%03d() {}\n", i)
	}
	w.write("api.go", before.String())
	w.write("q/q.go", "package q\n")
	w.commit("base")
	w.write("q/q.go", "package q\nfunc Q() {}\n")
	w.write("api.go", "package review\nfunc Added() {}\n")
	entries := make([]string, 500)
	for i := range entries {
		entries[i] = fmt.Sprintf(`{"name":"Claim %03d","impact":"compatible","old":{"path":"api.go","start":2,"end":3}}`, i)
	}
	seed := w.seedFile("seed.json", `{"interface":[`+strings.Join(entries, ",")+`]}`)
	p := w.start(procOptions{extra: []string{goCache(t)}}, "uncommitted", "--seed", seed)
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.waitTrue("the unfiltered rail count", ifaceEntry+`.getAttribute("aria-label").endsWith("127")`)
	pg.eval(`(() => {
		const real = window.fetch;
		const live = {page: 0, quote: 0};
		window.rvwPeak = {page: 0, quote: 0};
		window.rvwHoldQuote = new Promise(resolve => window.rvwReleaseQuote = resolve);
		window.rvwFailMatch = true;
		window.fetch = async (input, init) => {
			const url = new URL(input, location.href);
			if (!url.pathname.startsWith("/api/interface/")) return real(input, init);
			const k = url.pathname.endsWith("/quotes") ? "quote" : "page";
			window.rvwPeak[k] = Math.max(++live[k], window.rvwPeak[k]);
			try {
				if (url.searchParams.get("filter") === "matches" && window.rvwFailMatch) {
					window.rvwFailMatch = false;
					return new Response("test read failure", {status: 500});
				}
				const reply = await real(input, {...init, signal: undefined});
				await reply.clone().text();
				if (k === "quote") {
					window.rvwHeld = true;
					await window.rvwHoldQuote;
				}
				return reply;
			} finally { live[k]--; }
		};
	})()`, nil)
	pg.click("Interface changes", ifaceEntry, 0)
	pg.waitTrue("the first quote response held", `window.rvwHeld === true`)
	const controls = ".interface-controls"
	const focus = `document.activeElement.querySelector(".interface-name")?.textContent`
	pg.click("package", ifaceRow(0)+`.querySelector(".interface-package")`, 0)
	pg.waitTrue("narrowed to one package", `document.querySelector(".interface-controls").textContent.includes("of 126") && document.querySelector(".interface-clear")?.textContent.includes("example.com/review")`)
	pg.click("First breaking", button(controls, "First breaking"), 0)
	pg.waitTrue("the first breaking row", focus+` === "F000"`)
	pg.eval(`window.rvwReleaseQuote()`, nil)
	pg.waitTrue("the filtered, original quote", ifaceRow(0)+`.querySelector(".interface-text")?.textContent === "func F000() {}"`)
	pg.click("overlap", ifaceRow(0)+`.querySelector(".interface-overlap")`, 0)
	pg.waitTrue("manual retry", `document.querySelector(".interface-body")?.textContent.includes("test read failure")`)
	pg.click("retry that association", button(".interface-body", "Retry"), 0)
	const firstClaim = `document.querySelector(".interface-agent code")?.textContent`
	pg.waitTrue("the first association", firstClaim+` === "Claim 000"`)
	if !pg.bool(`document.querySelector(".interface-agent").textContent.includes("2 matching declarations") &&
		document.querySelector(".interface-different").textContent === "different impact"`) {
		pg.fatalf("overlap missing its multiplicity or impact comparison")
	}
	pg.click("more associations", button(".interface-body", "Next"), 0)
	pg.waitTrue("new associations", firstClaim+` !== undefined && `+firstClaim+` !== "Claim 000"`)
	if !pg.bool(`document.querySelectorAll(".interface-row,.interface-agent").length <= 50`) {
		pg.fatalf("expanded changes exceed the presentation budget")
	}

	pg.click("next report page", button(controls, "Next page"), 0)
	const first = `document.querySelector(".interface-index-item code")?.textContent`
	pg.waitTrue("the next page", first+` !== undefined && `+first+` !== "F000"`)
	name := pg.text(first)
	var at int
	if _, err := fmt.Sscanf(name, "F%d", &at); err != nil {
		t.Fatal(err)
	}
	pg.click("first entry on the page", `document.querySelector(".interface-index-item")`, 0)
	pg.waitTrue("the focused entry", focus+` === `+jsString(name))
	pg.click("Previous breaking", button(controls, "Previous breaking"), 0)
	pg.waitTrue("the last breaking row of the preceding page", focus+` === `+jsString(fmt.Sprintf("F%03d", at-1)))
	pg.eval(`window.addEventListener("click", () => window.rvwAt = document.querySelector(".interface-rows").scrollTop, {capture:true, once:true})`, nil)
	pg.click("source", `[...document.querySelectorAll(".interface-open")].find(b => b.textContent === `+jsString(fmt.Sprintf("api.go:%d", at+1))+`)`, 0)
	pg.waitTrue("the old declaration", "!"+ifaceShown+" && "+selectedLine("old", at+1))
	pg.click("return to changes", ifaceEntry, 0)
	pg.waitTrue("restored filtered position", `document.querySelector(".interface-rows").scrollTop === window.rvwAt && window.rvwAt > 0 &&
		document.querySelector(".interface-clear") !== null && document.activeElement.classList.contains("interface-open")`)
	pg.click("Next breaking", button(controls, "Next breaking"), 0)
	pg.waitTrue("the same original breaking change", focus+` === `+jsString(name))
	pg.click("Agent", button(controls, "Agent"), 0)
	pg.waitTrue("the original list", first+` === "Claim 000"`)
	pg.waitTrue("the agent quote", ifaceRow(0)+`.querySelectorAll(".interface-line.del").length === 2`)
	if !pg.bool(ifaceEntry + `.getAttribute("aria-label").endsWith("127") && window.rvwPeak.quote === 1 && window.rvwPeak.page === 1`) {
		pg.fatalf("rail count changed or reads overlapped. Peak reads %s", pg.text(`JSON.stringify(window.rvwPeak)`))
	}
	t.Logf("peak requests %s, mounted rows %s", pg.text(`JSON.stringify(window.rvwPeak)`), pg.text(`String(document.querySelectorAll(".interface-row").length)`))
	pg.noPageErrors()
}
