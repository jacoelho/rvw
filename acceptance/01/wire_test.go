//go:build darwin

// Package wire_test compares the HTTP API of the current build with that of the commit before the
// request and reply types moved.
package wire_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/acceptance/support"
)

const baseCommit = "02641da0ad9cf2219edaed1f8f4a48db609ac3b7"

// TestRepliesMatchBaseBuild sends the same requests to a build of baseCommit and to the current
// build, each on its own copy of one repository, and expects the same status, Content-Type and body.
func TestRepliesMatchBaseBuild(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOCACHE").Output()
	if err != nil {
		t.Fatalf("go env GOCACHE: %v", err)
	}
	goCache := strings.TrimSpace(string(out))

	var base, current []exchange
	var routes []string
	recorded := t.Run("record", func(t *testing.T) {
		t.Run("base", func(t *testing.T) {
			t.Parallel()
			binary, source := support.BuildCommit(t, baseCommit)
			routes = registeredRoutes(t, source)
			base = record(t, binary, goCache)
		})
		t.Run("current", func(t *testing.T) {
			t.Parallel()
			current = record(t, support.BuildCurrent(t), goCache)
		})
	})
	if !recorded {
		t.Fatal("a build could not be recorded, so nothing was compared")
	}
	requireScenario(t, base, routes)
	if len(base) != len(current) {
		t.Fatalf("base answered %d requests, current %d", len(base), len(current))
	}
	for k, want := range base {
		if d := difference(want, current[k]); d != "" {
			t.Errorf("%s: %s %s\n%s", want.name, want.method, want.path, d)
		}
	}
}

var registration = regexp.MustCompile(`HandleFunc\("([A-Z]+ /api/[^"]+)"`)

// registeredRoutes returns the route patterns the source in dir registers.
func registeredRoutes(t *testing.T, dir string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "internal", "server", "server.go"))
	if err != nil {
		t.Fatal(err)
	}
	var routes []string
	for _, m := range registration.FindAllStringSubmatch(string(data), -1) {
		routes = append(routes, m[1])
	}
	return routes
}

// requireScenario fails the test when the base build's replies show that the scenario covers less
// than it must: a status it meant to reach, a refusal the ticket names, or a route.
func requireScenario(t *testing.T, base []exchange, routes []string) {
	t.Helper()
	mux := http.NewServeMux()
	for _, route := range routes {
		mux.HandleFunc(route, http.NotFound)
	}
	served := map[string]bool{}
	reached := map[int]bool{}
	for _, e := range base {
		if e.status != e.want {
			t.Errorf("scenario: %s: %s %s: the base build answered %d, want %d; body %.300q", e.name, e.method, e.path, e.status, e.want, e.body)
		}
		reached[e.status] = true
		if e.status < 300 {
			_, route := mux.Handler(httptest.NewRequestWithContext(t.Context(), e.method, e.path, http.NoBody))
			served[route] = true
		}
	}
	const routesAtBase = 21
	if len(routes) != routesAtBase {
		t.Errorf("scenario: found %d routes in the base source, want %d: %q", len(routes), routesAtBase, routes)
	}
	for _, route := range routes {
		if !served[route] {
			t.Errorf("scenario: no successful request to %s", route)
		}
	}
	for _, status := range []int{400, 401, 404, 409, 412, 428} {
		if !reached[status] {
			t.Errorf("scenario: no reply with status %d", status)
		}
	}
	requireChangedPaths(t, base)
}

// requireChangedPaths checks that the file indexes the scenario uses name the files it means.
func requireChangedPaths(t *testing.T, base []exchange) {
	t.Helper()
	k := slices.IndexFunc(base, func(e exchange) bool { return e.name == "seeded session" })
	if k < 0 {
		t.Fatal("scenario: no seeded session")
	}
	var session struct {
		Files []struct {
			OldPath string `json:"old_path"`
			NewPath string `json:"new_path"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(strings.Replace(base[k].body, "<interval>", "0", 1)), &session); err != nil {
		t.Fatalf("scenario: decode the seeded session: %v", err)
	}
	var paths []string
	for _, f := range session.Files {
		if f.NewPath == "" {
			f.NewPath = f.OldPath
		}
		paths = append(paths, f.NewPath)
	}
	if !slices.Equal(paths, changedPaths) {
		t.Errorf("scenario: changed files %q, want %q", paths, changedPaths)
	}
}
