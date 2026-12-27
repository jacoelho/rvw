package review_test

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

func stepsSeed(steps ...string) string {
	return `{"steps": [` + strings.Join(steps, ",\n") + `]}`
}

func assertStepProblems(t *testing.T, err error, want ...string) {
	t.Helper()
	se, ok := errors.AsType[*review.SeedError](err)
	if !ok {
		t.Fatalf("err = %v; want a *SeedError", err)
	}
	if len(se.Problems) != len(want) {
		t.Fatalf("problems = %q; want %d naming %q", se.Problems, len(want), want)
	}
	for i, w := range want {
		if !strings.Contains(se.Problems[i], w) {
			t.Errorf("problem %d = %q; want it to contain %q", i, se.Problems[i], w)
		}
	}
}

// assertSeedRefused checks that Start refuses the seed document with one problem that contains each
// of wants, and writes no draft.
func assertSeedRefused(t *testing.T, fx *fixture, doc string, wants ...string) {
	t.Helper()
	st := openStore(t, t.TempDir(), review.DraftKey(fx.last))
	_, _, err := review.Start(t.Context(), st, fx.last, review.Fresh{Seed: parseSeed(t, doc)})
	for _, want := range wants {
		assertStepProblems(t, err, want)
	}
	if fileExists(t, st.Path()) {
		t.Fatal("a rejected seed wrote a draft")
	}
}

// assertNamesLimit checks that Start refuses the seed document with a problem that contains want
// among others.
func assertNamesLimit(t *testing.T, fx *fixture, doc, want string) {
	t.Helper()
	_, err := startSeed(t, fx, doc)
	se, ok := errors.AsType[*review.SeedError](err)
	if !ok || !slices.ContainsFunc(se.Problems, func(p string) bool { return strings.Contains(p, want) }) {
		t.Fatalf("err = %v; want it to name the limit: %q", err, want)
	}
}

// startOnRestoredDraft starts a review with the seed document on a draft that an earlier session left.
func startOnRestoredDraft(t *testing.T, fx *fixture, doc string) (*review.Session, review.Opening) {
	t.Helper()
	dir := t.TempDir()
	s, _ := fx.start(t, dir, review.Seed{})
	if err := s.SetSummary("kept"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, o, err := review.Start(t.Context(), openStore(t, dir, review.DraftKey(fx.last)), fx.last, review.Fresh{Seed: parseSeed(t, doc)})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !o.Resumed() {
		t.Fatal("Start did not resume the draft")
	}
	return s, o
}

// refreshPastMovedFiles starts a review with the seed document and refreshes it to a snapshot in which
// gone.txt is no longer changed and old.txt is named new.txt.
func refreshPastMovedFiles(t *testing.T, doc string) (*review.Session, *source.Snapshot) {
	t.Helper()
	r := newRefreshRepo(t)
	dir := t.TempDir()
	snap := r.snapshot(t)
	s, _, err := review.Start(t.Context(), openStore(t, dir, review.DraftKey(snap)), snap, review.Fresh{Seed: parseSeed(t, doc)})
	if err != nil {
		t.Fatal(err)
	}
	write(r.git, "gone.txt", numbered("gone", 5))
	if err := os.Rename(r.git.Path("old.txt"), r.git.Path("new.txt")); err != nil {
		t.Fatal(err)
	}
	next := r.snapshot(t)
	if _, err := s.Refresh(t.Context(), next, returns(openStore(t, dir, review.DraftKey(next)))); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	return s, next
}

func TestParseSeedStepsDocument(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"neither comments nor steps": `{}`,
		"null steps only":            `{"steps": null}`,
		"empty steps":                `{"steps": []}`,
		"steps not an array":         `{"steps": {}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := review.ParseSeed(strings.NewReader(doc)); err == nil {
				t.Fatal("ParseSeed accepted the document")
			}
		})
	}
	if seed := parseSeed(t, stepsSeed(`{"title": "t", "files": ["a.go"]}`)); seed.Len() != 0 {
		t.Fatalf("a seed of steps only has %d comments", seed.Len())
	}
}

// TestStartSeedSteps covers REQ-CMT-014: files are named by display path in the agent's order,
// a deleted file by its old path and a renamed one by its new path.
func TestStartSeedSteps(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	title := strings.Repeat("t", int(review.MaxStepTextBytes))
	s, err := startSeed(t, fx, stepsSeed(
		`{"title": "`+title+`", "note": "why", "files": ["ren.go", "del.go"]}`,
		`{"title": "Callers", "files": ["b.go", "a.go"]}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	want := []review.Step{
		{Title: title, Note: "why", Files: []int{sourcetest.FileIndex(t, fx.last, pathRenNew), sourcetest.FileIndex(t, fx.last, pathDeleted)}},
		{Title: "Callers", Files: []int{sourcetest.FileIndex(t, fx.last, pathB), sourcetest.FileIndex(t, fx.last, pathA)}},
	}
	if got := s.Steps(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Steps = %+v; want %+v", got, want)
	}
	if n := len(s.Draft().Comments); n != 0 {
		t.Fatalf("steps added %d comments", n)
	}
}

func TestStartRejectsSeedSteps(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	long := strings.Repeat("x", int(review.MaxStepTextBytes+1))
	tests := map[string]struct{ step, problem string }{
		"missing title":           {`{"files": ["b.go"]}`, "missing title"},
		"blank title":             {`{"title": "  ", "files": ["b.go"]}`, "blank title"},
		"title over the limit":    {`{"title": "` + long + `", "files": ["b.go"]}`, "title is 501 bytes"},
		"note over the limit":     {`{"title": "t", "note": "` + long + `", "files": ["b.go"]}`, "note is 501 bytes"},
		"title with a CR":         {`{"title": "a\rb", "files": ["b.go"]}`, "control character"},
		"note with a newline":     {`{"title": "t", "note": "a\nb", "files": ["b.go"]}`, "control character"},
		"no files":                {`{"title": "t", "files": []}`, "no files"},
		"missing files":           {`{"title": "t"}`, "no files"},
		"unknown member":          {`{"title": "t", "files": ["b.go"], "rank": 1}`, "rank"},
		"unknown path":            {`{"title": "t", "files": ["missing.go"]}`, "not a changed file"},
		"renamed file's old path": {`{"title": "t", "files": ["old.go"]}`, `name it "ren.go"`},
		"uncommentable file":      {`{"title": "t", "files": ["tab\tname.go"]}`, "cannot take a file comment"},
		"path named twice":        {`{"title": "t", "files": ["a.go"]}`, "already named by step 1"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assertSeedRefused(t, fx, stepsSeed(`{"title": "fine", "files": ["a.go"]}`, tt.step), "step 2: ", tt.problem)
		})
	}
}

func TestStartSeedStepCountLimit(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	steps := make([]string, review.MaxSteps+1)
	for k := range steps {
		steps[k] = fmt.Sprintf(`{"title": "t", "files": ["p%d.go"]}`, k)
	}
	assertNamesLimit(t, fx, stepsSeed(steps...), "seed has 501 steps")
}

// TestStartReportsCommentAndStepProblemsTogether: a bad comment and a bad step path are reported
// in one error.
func TestStartReportsCommentAndStepProblemsTogether(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	_, err := startSeed(t, fx, `{"comments": [{"target": "file", "path": "missing.go", "body": "x"}],
 "steps": [{"title": "t", "files": ["gone.go"]}]}`)
	assertStepProblems(t, err, "comment 1: ", "step 1: ")
}

// TestStartPlacesSeedStepsOnARestoredDraft covers REQ-CMT-014 and REQ-DRF-003: with a draft
// restored, a step path is placed as a refresh places it, and one that places nowhere is dropped
// and reported, not refused.
func TestStartPlacesSeedStepsOnARestoredDraft(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	s, o := startOnRestoredDraft(t, fx, stepsSeed(
		`{"title": "gone", "files": ["missing.go"]}`,
		`{"title": "kept", "files": ["old.go", "missing2.go", "a.go"]}`,
	))
	if got, want := o.DroppedSeedPaths(), []string{"missing.go", "missing2.go"}; !slices.Equal(got, want) {
		t.Errorf("DroppedSeedPaths = %q; want %q", got, want)
	}
	want := []review.Step{{Title: "kept", Files: []int{sourcetest.FileIndex(t, fx.last, pathRenNew), sourcetest.FileIndex(t, fx.last, pathA)}}}
	if got := s.Steps(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Steps = %+v; want %+v", got, want)
	}
}

// TestRefreshPlacesSteps covers REQ-SES-016: a renamed file stays in its step, a file that left
// the change is dropped, and a step left with no file is not kept.
func TestRefreshPlacesSteps(t *testing.T) {
	t.Parallel()
	s, next := refreshPastMovedFiles(t, stepsSeed(
		`{"title": "one", "files": ["gone.txt"]}`,
		`{"title": "two", "note": "n", "files": ["old.txt", "a.txt"]}`,
		`{"title": "three", "files": ["kept.txt"]}`,
	))
	want := []review.Step{
		{Title: "two", Note: "n", Files: []int{sourcetest.FileIndex(t, next, "new.txt"), sourcetest.FileIndex(t, next, "a.txt")}},
		{Title: "three", Files: []int{sourcetest.FileIndex(t, next, "kept.txt")}},
	}
	if got := s.Steps(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Steps = %+v; want %+v", got, want)
	}
}
