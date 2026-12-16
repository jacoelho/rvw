//go:build darwin

package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	deriveBase = "package p\n\ntype T struct{}\n\nfunc (T) M() {}\n\ntype base struct{}\n\nfunc F(a int) int { return a }\n\nfunc Body() int { return 1 }\n"
	deriveHead = "package p\n\ntype T struct{}\n\ntype base struct{}\n\nfunc (base) Extra() {}\n\nfunc F(a, b int) int { return a + b }\n\nfunc Body() int { return 2 }\n\ntype N struct{}\n"
	deriveSeed = `{"interface":[
		{"name":"F","impact":"additive","new":{"path":"p/p.go","start":9,"end":9}},
		{"name":"N","impact":"compatible","new":{"path":"p/p.go","start":13,"end":13}},
		{"name":"--loud","impact":"additive","new":{"path":"cmd/tool/main.go","start":3,"end":3}}]}`
	derivedRows   = `JSON.stringify([...document.querySelectorAll(".interface-view .interface-row")].map((r) => [r.querySelector(".interface-name").textContent, r.querySelector(".interface-status").textContent, r.querySelector(".badge.rvw.interface-impact")?.textContent ?? "agent"].filter((s) => s !== "").join(" ")))`
	notDerivedRow = `[...document.querySelectorAll(".interface-not-derived li")].map((l) => l.textContent).join("|")`
	deriveDone    = `(document.querySelector(".interface-claims.busy") === null && document.querySelector(".interface-view .interface-row .badge.rvw") !== null)`
)

// deriveWorld is a module with two packages and a main package, edited in the worktree.
func deriveWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.write("go.mod", "module example.com/m\n\ngo 1.22\n")
	w.write("p/p.go", deriveBase)
	w.write("p/emb.go", "package p\n\ntype Emb struct{ base }\n")
	w.write("p/p_test.go", "package p\n")
	w.write("q/q.go", "package q\n\nfunc Q() {}\n")
	w.write("cmd/tool/main.go", "package main\n\nfunc main() {}\n")
	w.commit("base")
	w.write("p/p.go", deriveHead)
	w.write("p/p_test.go", "package p\n\nvar _ = F\n")
	w.write("q/q.go", "package q\n\nfunc Q() { undefined() }\n")
	w.write("cmd/tool/main.go", "package main\n\nfunc main() { println(\"loud\") }\n")
	return w
}

// deriveRepoState is the index, refs and local configuration; the worktree's edits show in the
// index's status by path alone, so the test's own edits leave it unchanged.
func deriveRepoState(w *world) string {
	w.t.Helper()
	return strings.Join([]string{
		w.git("status", "--porcelain=v2", "--untracked-files=all"),
		w.git("for-each-ref"),
		w.git("config", "--local", "--list"),
	}, "\n")
}

// goCache is the test's own build cache, so the child type-checks against compiled standard
// packages rather than building them under its empty HOME.
func goCache(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOCACHE").Output()
	if err != nil {
		t.Skipf("go env GOCACHE: %v", err)
	}
	return "GOCACHE=" + strings.TrimSpace(string(out))
}

// TestBrowserDerivedInterface covers AC-API-001.
func TestBrowserDerivedInterface(t *testing.T) {
	t.Parallel()
	w := deriveWorld(t)
	tmp := t.TempDir()
	before := deriveRepoState(w)
	p := w.start(procOptions{extra: []string{goCache(t), "TMPDIR=" + tmp}}, "uncommitted", "--seed", w.seedFile("seed.json", deriveSeed))
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("the entry", ifaceEntry, 0)
	pg.waitTrue("the view shown", ifaceShown)
	deadline := time.Now().Add(90 * time.Second)
	for !pg.bool(deriveDone) {
		if time.Now().After(deadline) {
			pg.fatalf("derivation still running after 90 s: %s", pg.text(`document.querySelector(".interface-head").textContent`))
		}
		time.Sleep(200 * time.Millisecond)
	}
	want := `["Emb modified compatible by apidiff","F modified breaking","N added compatible by apidiff","T.M removed breaking","--loud added agent"]`
	if got := pg.text(derivedRows); got != want {
		pg.fatalf("rows = %s\nwant %s", got, want)
	}
	if got := pg.text(`document.querySelector(".interface-claims").innerText`); !strings.Contains(got, "4 symbols") || !strings.Contains(got, "0 package diagnostics") {
		pg.fatalf("Go summary = %q, want separate symbol and package diagnostic totals", got)
	}
	pg.waitTrue("status and verdict in the index", `[...document.querySelectorAll(".interface-index-item")].some(b =>
		b.innerText.includes("T.M") && b.innerText.includes("removed") && b.innerText.includes("breaking"))`)
	pg.click("analysis scope", `document.querySelector(".interface-scope summary")`, 0)
	pg.waitTrue("effective build settings", `document.querySelector(".interface-scope[open]")?.innerText.includes("cgo off")`)
	pg.click("collapse scope", `document.querySelector(".interface-scope summary")`, 0)
	pg.waitTrue("unchecked directory", `document.querySelector(".interface-not-derived li") !== null`)
	if got := pg.text(notDerivedRow); !strings.HasPrefix(got, "qnew:") || !strings.Contains(got, "q.go:") || !strings.Contains(got, "undefined") {
		pg.fatalf("not derived = %q; want q with its type error", got)
	}
	if !pg.bool(ifaceRow(0) + `.querySelector(".interface-untouched") !== null`) {
		pg.fatalf("Emb's range in the unchanged emb.go is not shown as a location")
	}
	pg.waitTrue("F's quotes", fmt.Sprintf(ifaceQuoted, ifaceRow(1))+` === `+jsString(`["-|func F(a int) int { return a }","+|func F(a, b int) int { return a + b }"]`))

	pg.click("F overlap", ifaceRow(1)+`.querySelector(".interface-overlap")`, 0)
	pg.waitTrue("different impact", ifaceRow(1)+`.querySelector(".interface-different")?.textContent==="different impact"`)
	w.write("p/p.go", strings.Replace(deriveHead, "func F(a, b int) int { return a + b }", "func F(a int) int { return a }", 1))
	changed := time.Now()
	for !pg.bool(changedBanner + ` !== null`) {
		if time.Since(changed) > 20*time.Second {
			pg.fatalf("no change notice 20 s after the worktree changed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	pg.eval(`window.rvwBeforeReload = true`, nil)
	pg.click("Refresh in the notice", button(".changed-banner", "Refresh"), 0)
	pg.waitTrue("the reloaded page", `window.rvwBeforeReload === undefined && document.readyState === "complete" && document.querySelector(".tree-row") !== null`)
	pg.ready()
	pg.click("the entry", ifaceEntry, 0)
	pg.waitTrue("the view shown", ifaceShown)
	deadline = time.Now().Add(90 * time.Second)
	for !pg.bool(deriveDone) {
		if time.Now().After(deadline) {
			pg.fatalf("derivation still running after 90 s")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if got := pg.text(derivedRows); strings.Contains(got, `"F `) {
		pg.fatalf("rows after reverting F = %s; want no F", got)
	}
	pg.noPageErrors()
	pg.click("Finish…", button("header", "Finish…"), 0)
	pg.sendAndCheck()
	if code := p.exitCode(); code != 0 {
		t.Fatalf("exit code %d; stderr:\n%s", code, p.stderr)
	}
	if after := deriveRepoState(w); after != before {
		t.Errorf("repository state =\n%s\nwant\n%s", after, before)
	}
	if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
		t.Errorf("TMPDIR holds %v (%v); want nothing", entries, err)
	}
}

// TestBrowserDerivedInterfaceNoGo covers AC-API-001 without go on PATH: every package is named as
// not derived.
func TestBrowserDerivedInterfaceNoGo(t *testing.T) {
	t.Parallel()
	w := deriveWorld(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	p := w.start(procOptions{extra: []string{"PATH=" + fakeBin + ":" + bin}}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("the entry", ifaceEntry, 0)
	pg.waitTrue("not derived", `document.querySelector(".interface-not-derived li") !== null`)
	const notDerived = `JSON.stringify([...document.querySelectorAll(".interface-not-derived li")].map((l) => l.querySelector("code").textContent + " " + l.querySelector("span").textContent))`
	if got := pg.text(notDerived); !strings.HasPrefix(got, `["p `) || !strings.Contains(got, `","q `) || strings.Count(got, "the go command is not on PATH") < 2 {
		pg.fatalf("unchecked libraries = %s", got)
	}
	pg.click("Files", `document.querySelector('.rail-item[data-view="files"]')`, 0)
	pg.click("Interface changes", ifaceEntry, 0)
	pg.click("Finish…", button("header", "Finish…"), 0)
	pg.click("Add review comment", button("dialog", "Add review comment…"), 0)
	pg.waitFocus("editor", dialogEditor)
	pg.insertText("Verify the command manually.")
	pg.cmdEnter()
	pg.waitTrue("saved comment", dialogBodies+` === '["Verify the command manually."]'`)
	pg.noPageErrors()
	if got := pg.sendAndCheck(); !strings.Contains(got, "> Verify the command manually.") {
		t.Fatal("comment not delivered")
	}
}

func evidenceWorld(t *testing.T) (*world, string) {
	t.Helper()
	w := newWorld(t)
	w.write("go.mod", "module example.org/e\n\ngo 1.22\n")
	w.write("lib/api.go", "package lib\nfunc A() {}\nfunc B() {}\nfunc Count() int { return 1 }\n")
	w.write("lib/base.go", "package lib\ntype base struct{}\nfunc (base) Extra() {}\n")
	w.write("lib/emb.go", "package lib\ntype Emb struct{base}\n")
	w.write("lost/x.go", "package lost\nfunc X() {}\n")
	w.write("bad/y.go", "package bad\nfunc Y() {}\n")
	w.commit("before")
	w.write("lib/api.go", "package lib\nfunc A(int) {}\nfunc B(string) {}\nfunc Count() int { return -1 }\n")
	w.write("lib/base.go", "package lib\ntype base struct{}\n")
	w.git("rm", "lost/x.go")
	w.write("bad/y.go", "package !\n")
	return w, w.seedFile("evidence.json", `{"interface":[{"name":"Update","impact":"compatible","old":{"path":"lib/api.go","start":2,"end":3},"new":{"path":"lib/api.go","start":2,"end":3}}]}`)
}

func TestBrowserEvidence(t *testing.T) {
	t.Parallel()
	w, seed := evidenceWorld(t)
	p := w.start(procOptions{extra: []string{goCache(t)}}, "uncommitted", "--seed", seed)
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("interface", ifaceEntry, 0)
	pg.waitTrue("Go report", deriveDone)
	pg.waitTrue("bad source", `document.querySelector(".interface-not-derived li")?.textContent.includes("badnew:")`)
	if got := pg.text(derivedRows); got != `["A modified breaking","B modified breaking","Emb modified breaking","X removed breaking"]` {
		pg.fatalf("report %s", got)
	}
	if !pg.bool(`document.querySelectorAll(".interface-overlap").length===2 && document.querySelector(".interface-summary").textContent.includes("1 listed")`) {
		pg.fatalf("missing overlapping seed links")
	}
	if !pg.bool(ifaceRow(2) + `.querySelectorAll(".interface-untouched").length===2 && ` + ifaceRow(2) + `.querySelector(".interface-open")?.textContent==="lib/base.go:3"`) {
		pg.fatalf("affected declaration or cause is wrong")
	}
	pg.click("Breaking", button(".interface-controls", "Breaking"), 0)
	pg.waitTrue("Breaking filter", `document.querySelector(".interface-filter [aria-pressed=true]").textContent==="Breaking"`)
	for i, side := range []string{"old", "new"} {
		pg.click("B "+side, ifaceRow(1)+fmt.Sprintf(`.querySelectorAll(".interface-open")[%d]`, i), 0)
		pg.waitTrue("B at line 3", shownPath+`==="lib/api.go" && `+fileLoaded+` && `+selectedLine(side, 3))
		pg.click("return", ifaceEntry, 0)
		pg.waitTrue("focus and filter restored", `document.querySelector(".interface-filter [aria-pressed=true]").textContent==="Breaking" && document.activeElement===`+ifaceRow(1)+fmt.Sprintf(`.querySelectorAll(".interface-open")[%d]`, i))
	}
	if len(p.session().Viewed) != 0 {
		pg.fatalf("navigation marked a file viewed")
	}
	pg.noPageErrors()
}

func TestBrowserSupersededQuote(t *testing.T) {
	t.Parallel()
	w := deriveWorld(t)
	p := w.start(procOptions{extra: []string{goCache(t)}}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.eval(`(()=>{
 const real=window.fetch
 window.fetch=async(input,init)=>{
  if(!String(input).startsWith("/api/interface/derived/quotes"))return real(input,init)
  const resp=await real(input,{...init,signal:undefined})
  await resp.clone().text()
  await new Promise(resolve=>window.releaseQuote=resolve)
  return resp
 }
 })()`, nil)
	pg.click("interface", ifaceEntry, 0)
	pg.waitTrue("completed quote", `typeof window.releaseQuote==="function"`)
	pg.click("Finish…", button("header", "Finish…"), 0)
	pg.waitFocus("summary", summaryField)
	pg.insertText("Unsaved thoughts")
	for _, g := range []string{"1", "2"} {
		w.write("p/p.go", deriveHead+"\nvar Added"+g+" int\n")
		if status, _ := p.doWith(http.MethodPost, "/api/refresh", "", http.Header{"Rvw-Generation": {g}}); status != 200 {
			t.Fatalf("refresh %s: %d", g, status)
		}
	}
	pg.waitTrue("reload prompt", supersededBanner+`!==null`)
	pg.eval(`window.releaseQuote()`, nil)
	pg.waitTrue("preserved editor", summaryField+`.value==="Unsaved thoughts"`)
	if pg.bool(`document.querySelector(".interface-text")!==null`) {
		pg.fatalf("late quote was rendered")
	}
	pg.noPageErrors()
}

func TestBrowserKindAndValue(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.write("go.mod", "module example.com/m\n\ngo 1.22\n")
	w.write("api.go", "package api\nfunc F() {}\nconst N = 1\n")
	w.commit("before")
	w.write("api.go", "package api\nvar F func()\nconst N = 2\n")
	p := w.start(procOptions{extra: []string{goCache(t)}}, "uncommitted")
	p.waitURL()
	pg := openPage(t, p)
	pg.ready()
	pg.click("Interface changes", ifaceEntry, 0)
	pg.waitTrue("the kind and value report", deriveDone)
	if got := pg.text(derivedRows); got != `["F modified compatible by apidiff","N modified breaking"]` {
		pg.fatalf("kind and value report %s", got)
	}
	if !pg.bool(ifaceRow(0) + `.textContent.includes("function to variable") && ` + ifaceRow(1) + `.textContent.includes("value changed from 1 to 2") && !document.querySelector(".interface-relationship")`) {
		pg.fatalf("missing reasons or unexpected claim without a seed")
	}
	pg.click("Breaking", button(".interface-controls", "Breaking"), 0)
	pg.waitTrue("the second original symbol", ifaceRow(0)+`?.querySelector(".interface-name").textContent==="N"`)
	pg.waitTrue("the constant's exact quotes", fmt.Sprintf(ifaceQuoted, ifaceRow(0))+` === `+jsString(`["-|const N = 1","+|const N = 2"]`))
	pg.noPageErrors()
}
