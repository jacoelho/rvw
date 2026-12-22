package review_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/review"
)

func runningIDs(t *testing.T, dir string) []string {
	t.Helper()
	running, err := review.RunningReviews(dir, "/w")
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, r := range running {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestRunningReviewsListsLiveReviewsOfTheWorktreeOldestFirst(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	stores := map[string]*review.Store{}
	for key, r := range map[string]review.Running{
		"a":       {ID: "late", Worktree: "/w", Started: start.Add(time.Hour)},
		"b":       {ID: "early", Worktree: "/w", Started: start},
		"c":       {ID: "elsewhere", Worktree: "/other", Started: start},
		"d":       {ID: "early", Worktree: "/w", Started: start}, // a refresh holds two drafts for a moment
		"silent":  {},
		"release": {ID: "ended", Worktree: "/w", Started: start},
	} {
		stores[key] = openStore(t, dir, key)
		if key == "silent" {
			continue
		}
		if err := stores[key].SetRunning(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := stores["release"].Close(); err != nil {
		t.Fatal(err)
	}
	if got, want := runningIDs(t, dir), []string{"early", "late"}; !slices.Equal(got, want) {
		t.Errorf("running reviews = %q, want %q", got, want)
	}
}

func TestRunningReviewsSeesAnotherProcessUntilItIsKilled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	kill := holdLock(t, dir)
	if got, want := runningIDs(t, dir), []string{"stale"}; !slices.Equal(got, want) {
		t.Errorf("running reviews while the process runs = %q, want %q", got, want)
	}
	kill()
	if got := runningIDs(t, dir); len(got) != 0 {
		t.Errorf("running reviews after the process was killed = %q, want none", got)
	}
}

func TestRunningReviewsWithoutDraftDirectory(t *testing.T) {
	t.Parallel()
	if got := runningIDs(t, t.TempDir()+"/missing"); len(got) != 0 {
		t.Errorf("running reviews = %q, want none", got)
	}
}
