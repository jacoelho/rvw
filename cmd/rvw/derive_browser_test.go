//go:build darwin

package main

import (
	"fmt"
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
	derivedRows   = `JSON.stringify([...document.querySelectorAll(".interface-view .interface-row")].map((r) => [r.querySelector(".interface-name").textContent, r.querySelector(".interface-status").textContent, r.querySelector(".badge.rvw.interface-impact")?.textContent ?? "agent", r.querySelector(".interface-unlisted") ? "unlisted" : "", r.querySelector(".interface-disagrees") ? "disagrees" : ""].filter((s) => s !== "").join(" ")))`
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
	pg.click("the entry", `document.querySelector(".interface-item")`, 0)
	pg.waitTrue("the view shown", ifaceShown)
	deadline := time.Now().Add(90 * time.Second)
	for !pg.bool(deriveDone) {
		if time.Now().After(deadline) {
			pg.fatalf("derivation still running after 90 s: %s", pg.text(`document.querySelector(".interface-head").textContent`))
		}
		time.Sleep(200 * time.Millisecond)
	}
	want := `["Emb modified additive unlisted","F modified breaking disagrees","N added additive","T.M removed breaking unlisted","--loud added agent"]`
	if got := pg.text(derivedRows); got != want {
		pg.fatalf("rows = %s\nwant %s", got, want)
	}
	// The row is the package's directory, q, followed by its type error at q/q.go.
	if got := pg.text(notDerivedRow); !strings.HasPrefix(got, "qq/q.go:") || !strings.Contains(got, "undefined") {
		pg.fatalf("not derived = %q; want q with its type error", got)
	}
	if !pg.bool(ifaceRow(0) + `.querySelector(".interface-untouched") !== null`) {
		pg.fatalf("Emb's range in the unchanged emb.go is not shown as a location")
	}
	pg.waitTrue("F's quotes", fmt.Sprintf(ifaceQuoted, ifaceRow(1))+` === `+jsString(`["-|func F(a int) int { return a }","+|func F(a, b int) int { return a + b }"]`))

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
	pg.click("the entry", `document.querySelector(".interface-item")`, 0)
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
	pg.click("the entry", `document.querySelector(".interface-item")`, 0)
	pg.waitTrue("not derived", `document.querySelector(".interface-not-derived li") !== null`)
	const notDerived = `JSON.stringify([...document.querySelectorAll(".interface-not-derived li")].map((l) => l.querySelector("code").textContent + " " + l.querySelector("span").textContent))`
	if got := pg.text(notDerived); got != `["p the go command is not on PATH","q the go command is not on PATH"]` {
		pg.fatalf("not derived = %s; want p and q, the library packages", got)
	}
	pg.noPageErrors()
}
