package source

import (
	"strings"
	"testing"
)

func TestRawSideModes(t *testing.T) {
	t.Parallel()
	zero, id := strings.Repeat("0", 40), strings.Repeat("a", 40)
	for _, rec := range []string{
		":100777 100644 " + id + " " + id + " M",
		":100755 040000 " + id + " " + id + " T",
		":100644 000000 " + id + " " + zero + " M",
		":100644 100755 " + zero + " " + id + " A",
		":000000 120000 " + id + " " + id + " A",
		":160000 000000 " + id + " " + id + " D",
	} {
		if _, _, err := parseRaw([]byte(rec + "\x00path\x00")); err == nil {
			t.Errorf("accepted invalid raw modes in %q", rec)
		}
	}
}

func TestTreeEntryKinds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ mode, kind string }{
		{"100644", "commit"}, {"100755", "tree"}, {"120000", "tree"}, {"040000", "blob"}, {"160000", "blob"}, {"000000", "tree"}, {"100777", "blob"},
	} {
		if _, err := treeMode(tc.mode, tc.kind); err == nil {
			t.Errorf("accepted ls-tree mode %s for a %s", tc.mode, tc.kind)
		}
	}
}
