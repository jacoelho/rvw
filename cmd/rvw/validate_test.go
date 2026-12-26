//go:build darwin

package main

import (
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

const (
	validStepsSeed = `{"comments":[{"target":"file","path":"a.go","body":"Look here."}],"steps":[{"title":"Feature","files":["a.go"]}],
		"diagrams":[{"title":"Flow","nodes":[{"id":"a","label":"A","files":["a.go"]},{"id":"h","label":"Human"}],"edges":[{"from":"a","to":"h"}]}]}`
	invalidStepsSeed = `{"comments":[{"target":"line","path":"a.go","side":"new","line":31,"body":"past the end"}],"steps":[{"title":"Feature","files":["a.go","gone.go"]}],
		"diagrams":[{"title":"Flow","nodes":[{"id":"a","label":"A"}],"edges":[{"from":"a","to":"b"}]},{"title":"Files","nodes":[{"id":"a","label":"A","files":["lost.go"]}],"edges":[]}]}`
)

// rvwFiles lists every file rvw keeps under HOME: drafts, locks and ledgers.
func (w *world) rvwFiles() []string {
	w.t.Helper()
	files, err := filepath.Glob(filepath.Join(w.home, "Library", "Application Support", "rvw", "*", "*"))
	if err != nil {
		w.t.Fatal(err)
	}
	return files
}

// TestValidate covers AC-CMT-006: rvw validate exits 0 or 1 with the problems a start reports, for
// each source, and changes nothing.
func TestValidate(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	w.write("b.txt", "uncommitted\n")
	before, rvwBefore := w.repoState(), w.rvwFiles()
	valid := w.seedFile("valid.json", validStepsSeed)
	invalid := w.seedFile("invalid.json", invalidStepsSeed)

	for _, src := range [][]string{{"last"}, {"branch", "main"}, {"branch", "main", "--uncommitted"}} {
		p := w.run(append([]string{"validate", "--seed", valid}, src...)...)
		if code := p.cmd.ProcessState.ExitCode(); code != 0 || p.stdout.String() != "" {
			t.Errorf("validate %q with a valid seed: exit %d, stdout %q; want 0 and nothing; stderr:\n%s", src, code, p.stdout, p.stderr)
		}
		if _, ok := logRecord(p.stderr.String(), "the seed is valid"); !ok {
			t.Errorf("validate %q did not say the seed is valid; stderr:\n%s", src, p.stderr)
		}
		if _, ok := logRecord(p.stderr.String(), "review started"); ok {
			t.Errorf("validate %q served a review; stderr:\n%s", src, p.stderr)
		}
	}
	p := w.run("validate", "--seed", w.seedFile("uncommitted.json", `{"steps":[{"title":"New","files":["b.txt"]}]}`), "uncommitted")
	if code := p.cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("validate uncommitted: exit %d; want 0; stderr:\n%s", code, p.stderr)
	}

	p = w.run("validate", "--seed", invalid, "branch", "main")
	got, ok := logRecord(p.stderr.String(), "cannot validate the seed")
	if code := p.cmd.ProcessState.ExitCode(); code != 1 || !ok || p.stdout.String() != "" {
		t.Fatalf("validate with an invalid seed: exit %d, stdout %q; want 1 and a failure record; stderr:\n%s", code, p.stdout, p.stderr)
	}
	if after := w.repoState(); !maps.Equal(after, before) {
		t.Errorf("validation changed the repository:\nbefore %v\nafter  %v", before, after)
	}
	if after := w.rvwFiles(); !slices.Equal(after, rvwBefore) {
		t.Errorf("validation changed rvw's files: before %v, after %v", rvwBefore, after)
	}
	start := w.run("branch", "main", "--seed", invalid)
	want, _ := logRecord(start.stderr.String(), "cannot start the review")
	named := []string{"comment 1", "gone.go", "diagram 1: edge 1", "diagram 2: node 1", "lost.go"}
	if got["err"] != want["err"] || !containsAll(got["err"], named...) {
		t.Errorf("validate reports %q; a start reports %q; want the same, naming %q", got["err"], want["err"], named)
	}

	if p := w.run("validate", "--seed", valid, "branch", "no-such-ref"); p.cmd.ProcessState.ExitCode() != 1 {
		t.Errorf("an unresolvable source: exit %d; want 1; stderr:\n%s", p.cmd.ProcessState.ExitCode(), p.stderr)
	}
	for _, args := range [][]string{{"validate", "last"}, {"validate", "--seed", valid}, {"validate", "--seed", valid, "last", "--json"}} {
		if p := w.run(args...); p.cmd.ProcessState.ExitCode() != 2 {
			t.Errorf("%q: exit %d; want 2", args, p.cmd.ProcessState.ExitCode())
		}
	}
}

// TestValidateBesideASession covers REQ-CMT-015 and REQ-CMT-016 with a session running and a draft
// saved: validation takes no lock, keeps the strict step rules and notes the draft.
func TestValidateBesideASession(t *testing.T) {
	t.Parallel()
	w := featureWorld(t)
	s := w.start(procOptions{}, "branch", "main")
	s.waitServing()
	s.must(http.MethodPut, "/api/summary", `{"summary":"kept"}`, http.StatusNoContent)

	stale := w.seedFile("stale.json", `{"steps":[{"title":"Feature","files":["a.go","gone.go"]}],
		"diagrams":[{"title":"Flow","nodes":[{"id":"a","label":"A","files":["lost.go"]}],"edges":[]}]}`)
	p := w.run("validate", "--seed", stale, "branch", "main")
	if code := p.cmd.ProcessState.ExitCode(); code != 1 || !containsAll(p.stderr.String(), "gone.go", "lost.go") {
		t.Errorf("stale step and node paths with a draft saved: exit %d; want 1 naming gone.go and lost.go; stderr:\n%s", code, p.stderr)
	}
	p = w.run("validate", "--seed", w.seedFile("valid.json", validStepsSeed), "branch", "main")
	if code := p.cmd.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("validate beside a session: exit %d; want 0; stderr:\n%s", code, p.stderr)
	}
	if rec, ok := logRecord(p.stderr.String(), "a saved draft exists: a review would restore it, ignore the seed's comments and drop step and diagram node paths that name no changed file and interface changes whose ranges hold no changed line"); !ok || filepath.Dir(rec["path"]) != filepath.Join(w.home, "Library", "Application Support", "rvw", "drafts") {
		t.Errorf("validate did not note the saved draft (%v); stderr:\n%s", rec, p.stderr)
	}

	if got := s.session().Summary; got != "kept" {
		t.Errorf("the session's summary is %q after validation; want kept", got)
	}
	s.signal(syscall.SIGINT)
	if code := s.exitCode(); code != 130 {
		t.Fatalf("SIGINT: exit %d, want 130; stderr:\n%s", code, s.stderr)
	}
	if resumed, d := w.inspectDraft("branch", "main"); !resumed || d.Summary != "kept" {
		t.Errorf("after validation the draft is resumed=%v summary %q; want the session's", resumed, d.Summary)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}
