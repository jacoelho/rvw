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
	r.write(".gitignore", "ignored.go\n")
	r.write("same.go", "same\n")
	r.write("changed.go", "one\n")
	r.write("removed é.go", "removed\n")
	r.write("other.txt", "one\n")
	r.commit("base")
	r.write("changed.go", "two\n")
	r.write("staged.go", "staged\n")
	r.commit("head")
	r.write("changed.go", "three\n")
	r.write("other.txt", "three\n")
	r.write("untracked.go", "untracked\n")
	r.write("ignored.go", "ignored\n")
	r.remove("removed é.go")
	touched := time.Now().Add(time.Hour)
	if err := os.Chtimes(r.path("same.go"), touched, touched); err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(r.path(".git/index"))
	if err != nil {
		t.Fatal(err)
	}
	snap := resolve(t, r.dir, source.Last())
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
	if after, err := os.ReadFile(r.path(".git/index")); err != nil || string(after) != string(index) {
		t.Errorf("the index changed (%v)", err)
	}
	if _, err := snap.WorktreeDiffers(t.Context(), source.SideOld, isGo, 5); !errors.Is(err, source.ErrTreeLimit) {
		t.Errorf("more text than the limit gives %v, want ErrTreeLimit", err)
	}
}
