package source_test

import (
	"errors"
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/rvw/internal/source"
)

func TestWorktreeDiffersGivesTheTreesText(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.Write(".gitignore", "ignored.go\n")
	r.Write("same.go", "same\n")
	r.Write("changed.go", "one\n")
	r.Write("removed é.go", "removed\n")
	r.Write("other.txt", "one\n")
	r.Commit("base")
	r.Write("changed.go", "two\n")
	r.Write("staged.go", "staged\n")
	r.Commit("head")
	r.Write("changed.go", "three\n")
	r.Write("other.txt", "three\n")
	r.Write("untracked.go", "untracked\n")
	r.Write("ignored.go", "ignored\n")
	r.Remove("removed é.go")
	touched := time.Now().Add(time.Hour)
	if err := os.Chtimes(r.Path("same.go"), touched, touched); err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(r.Path(".git/index"))
	if err != nil {
		t.Fatal(err)
	}
	snap := resolve(t, r.Dir, source.Last())
	isGo := func(p string) bool { return strings.HasSuffix(p, ".go") }
	for name, tc := range map[string]struct {
		side source.Side
		want map[string]string
	}{
		"old": {source.SideOld, map[string]string{"changed.go": "one\n", "removed é.go": "removed\n", "staged.go": "", "untracked.go": ""}},
		"new": {source.SideNew, map[string]string{"changed.go": "two\n", "removed é.go": "removed\n", "untracked.go": ""}},
	} {
		texts, err := snap.WorktreeDiffers(t.Context(), tc.side, isGo, 1<<10)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, x := range texts {
			if _, twice := got[x.Path]; twice {
				t.Errorf("%s: %s is listed twice", name, x.Path)
			}
			got[x.Path] = string(x.Text)
		}
		if got["same.go"] == "same\n" {
			delete(got, "same.go") // Git may list a file that was only touched.
		}
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
	if after, err := os.ReadFile(r.Path(".git/index")); err != nil || string(after) != string(index) {
		t.Errorf("the index changed (%v)", err)
	}
	if _, err := snap.WorktreeDiffers(t.Context(), source.SideOld, isGo, 5); !errors.Is(err, source.ErrTreeLimit) {
		t.Errorf("more text than the limit gives %v, want ErrTreeLimit", err)
	}
}
