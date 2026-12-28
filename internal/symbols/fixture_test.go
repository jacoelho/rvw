package symbols_test

import (
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
	"github.com/jacoelho/rvw/internal/symbols"
)

func TestMain(m *testing.M) { gittest.Main(m) }

// review is a snapshot of the repository's last commit.
type review struct {
	t    testing.TB
	snap *source.Snapshot
}

func newReview(r *gittest.Repo) *review {
	r.TB.Helper()
	return &review{t: r.TB, snap: sourcetest.Resolve(r.TB, sourcetest.Open(r.TB, r.Dir), source.Last())}
}

func (v *review) changes(path string, since bool) symbols.Changes {
	v.t.Helper()
	i := sourcetest.FileIndex(v.t, v.snap, path)
	d, err := v.snap.Diff(v.t.Context(), i)
	if err != nil {
		v.t.Fatal(err)
	}
	return symbols.Asker{}.Changes(v.t.Context(), v.snap, i, d, since)
}

func (v *review) definitions(path string, side source.Side, line int) symbols.Definitions {
	v.t.Helper()
	return symbols.Asker{}.Definitions(v.t.Context(), v.snap, sourcetest.FileIndex(v.t, v.snap, path), side, line)
}
