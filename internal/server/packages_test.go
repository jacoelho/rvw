package server_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

func (f *fixture) packages() reviewapi.PackageGraph {
	f.t.Helper()
	resp := f.do(http.MethodGet, "/api/packages", "")
	f.mustStatus(resp, http.StatusOK, "packages")
	var g reviewapi.PackageGraph
	decode(f.t, resp.body, &g)
	var st reviewapi.Status
	resp = f.do(http.MethodGet, "/api/status", "")
	f.mustStatus(resp, http.StatusOK, "status")
	decode(f.t, resp.body, &st)
	if g.State != reviewapi.PackagesRunning && st.Packages != g.State {
		f.t.Errorf("status says packages are %q; the graph is %q", st.Packages, g.State)
	}
	return g
}

func (f *fixture) offersPackages() bool {
	f.t.Helper()
	resp := f.do(http.MethodGet, "/api/session", "")
	f.mustStatus(resp, http.StatusOK, "session")
	var s reviewapi.Session
	decode(f.t, resp.body, &s)
	return s.Packages
}

func (f *fixture) derivedPackages() reviewapi.PackageGraph {
	f.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		g := f.packages()
		if g.State != reviewapi.PackagesRunning {
			return g
		}
		if time.Now().After(deadline) {
			f.t.Fatal("the package graph is still running")
		}
	}
}

func packagesRepo(t *testing.T) *gittest.Repo {
	t.Helper()
	r := gittest.NewRepo(t)
	r.Write("go.mod", "module m\n")
	r.Write("a/a.go", "package a\n\nimport \"m/c\"\n")
	r.Write("b/b.go", "package b\n")
	r.Write("c/c.go", "package c\n")
	r.Commit("base")
	return r
}

// TestPackageGraphFollowsARefresh covers REQ-PKG-001 and REQ-PKG-003.
func TestPackageGraphFollowsARefresh(t *testing.T) {
	t.Parallel()
	r := packagesRepo(t)
	r.Write("a/a.go", "package a\n")
	r.Write("b/b.go", "package b\n\nimport \"m/c\"\n")
	f := newFixture(t, r, fixtureOptions{src: source.Uncommitted()})
	f.serveRun()
	if g := f.packages(); g.State != reviewapi.PackagesRunning {
		t.Errorf("before the session is served the graph is %q; want running", g.State)
	}
	if !f.offersPackages() {
		t.Error("the session offers no packages")
	}
	marks := func(g reviewapi.PackageGraph) string {
		var out []string
		for _, im := range g.Imports {
			out = append(out, g.Packages[im.From].Path+">"+g.Packages[im.To].Path+" "+string(im.Change))
		}
		return strings.Join(out, ", ")
	}
	g := f.derivedPackages()
	if got := marks(g); g.State != reviewapi.PackagesComplete || got != "m/a>m/c removed, m/b>m/c added" || len(g.Start) != 3 {
		t.Fatalf("graph %q %q starts with %v; want both marks and three packages", g.State, got, g.Start)
	}
	r.Write("a/a.go", "package a\n\nimport \"m/c\"\n")
	r.Write("b/b.go", "package b\n\nvar B int\n")
	f.refresh()
	g = f.derivedPackages()
	if got := marks(g); got != "m/a>m/c " || len(g.Start) != 1 || g.Packages[g.Start[0]].Path != "m/b" {
		t.Errorf("after the refresh the imports are %q and the start is %v; want no mark and only m/b", got, g.Start)
	}
}

func TestPackageGraphFailureGivesItsReason(t *testing.T) {
	t.Parallel()
	r := packagesRepo(t)
	r.Write("b/b.go", "package b\n\nvar B int\n")
	r.Commit("head")
	f := newFixture(t, r, fixtureOptions{})
	r.RemoveBlob("HEAD", "c/c.go")
	f.serveRun()
	f.loadSession()
	if g := f.derivedPackages(); g.State != reviewapi.PackagesFailed || !strings.Contains(g.Error, "c/c.go") || len(g.Packages) != 0 {
		t.Errorf("graph %q %q with %d packages; want failed, naming c/c.go, and none", g.State, g.Error, len(g.Packages))
	}
}

func TestPackageGraphNeedsOnlyGoFiles(t *testing.T) {
	t.Parallel()
	r := packagesRepo(t)
	r.Write("README.md", "a file that the graph does not need\n")
	r.Write("b/b.go", "package b\n\nvar B int\n")
	r.Commit("head")
	r.Write("b/b.go", "package b\n\nvar B string\n")
	r.Commit("next")
	f := newFixture(t, r, fixtureOptions{})
	r.RemoveBlob("HEAD", "README.md")
	f.serveRun()
	f.loadSession()
	if g := f.derivedPackages(); g.State != reviewapi.PackagesComplete {
		t.Errorf("without the content of README.md the graph is %q %q; want complete", g.State, g.Error)
	}
}

func TestNoGoPackageChangesOffersNoGraph(t *testing.T) {
	t.Parallel()
	r := packagesRepo(t)
	r.Write("b/b_test.go", "package b\n")
	r.Commit("head")
	f := newFixture(t, r, fixtureOptions{})
	f.serveRun()
	if f.offersPackages() {
		t.Error("the session offers packages for a change to a test file")
	}
	if g := f.packages(); g.State != reviewapi.PackagesNone {
		t.Errorf("graph is %q; want none", g.State)
	}
}
