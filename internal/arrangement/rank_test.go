package arrangement_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/arrangement"
)

func rank(files []arrangement.File, query string, limit int) []arrangement.Ranked {
	order := make([]int, len(files))
	for i := range order {
		order[i] = i
	}
	return arrangement.Rank(files, order, query, limit)
}

func paths(files []arrangement.File, ranked []arrangement.Ranked) string {
	names := make([]string, len(ranked))
	for k, r := range ranked {
		names[k] = files[r.File].Path
	}
	return strings.Join(names, " ")
}

func TestRankOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, query, files, want string
	}{
		{"a run in the file name beats scattered characters", "apits", "internal/api/tests.go web/src/api.ts", "web/src/api.ts internal/api/tests.go"},
		{"the file name beats a directory", "util", "pkg/util/other.go pkg/test_util.go internal/util.go", "internal/util.go pkg/test_util.go pkg/util/other.go"},
		{"camel case humps start words", "fbb", "web/foobarbaz.ts web/fooBarBaz.ts", "web/fooBarBaz.ts web/foobarbaz.ts"},
		{"equal scores keep the given order", "store", "b/store.go a/store.go", "b/store.go a/store.go"},
		{"a shorter path wins a tie", "x", "aa/x.go a/x.go", "a/x.go aa/x.go"},
		{"case is ignored", "README", "docs/readme.md", "docs/readme.md"},
		{"characters out of order do not match", "ba", "ab", ""},
		{"a query longer than the path does not match", "abc", "ab", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var files []arrangement.File
			for p := range strings.FieldsSeq(tc.files) {
				files = append(files, arrangement.File{Path: p})
			}
			if got := paths(files, rank(files, tc.query, 50)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRankRanges(t *testing.T) {
	t.Parallel()
	dotted := string(rune(0x130))
	for _, tc := range []struct {
		name, query string
		file        arrangement.File
		want        []arrangement.Ranked
	}{
		{"runs are joined", "apts", arrangement.File{Path: "src/api.ts"}, []arrangement.Ranked{{Ranges: [][2]int{{4, 6}, {8, 10}}}}},
		{"the old path of a rename", "legacy", arrangement.File{Path: "new.txt", OldPath: "legacy.txt"}, []arrangement.Ranked{{OnOldPath: true, Ranges: [][2]int{{0, 6}}}}},
		{"offsets count UTF-16 units", "b", arrangement.File{Path: string(rune(0x1F600)) + "b"}, []arrangement.Ranked{{Ranges: [][2]int{{2, 3}}}}},
		{"a letter whose lowercase is longer keeps the offsets", "b", arrangement.File{Path: dotted + "b"}, []arrangement.Ranked{{Ranges: [][2]int{{1, 2}}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := rank([]arrangement.File{tc.file}, tc.query, 50); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRankLimit(t *testing.T) {
	t.Parallel()
	files := make([]arrangement.File, 60)
	for i := range files {
		files[i].Path = fmt.Sprintf("f%02d.txt", i)
	}
	for _, query := range []string{"", "f"} {
		got := rank(files, query, 50)
		if len(got) != 50 || got[0].File != 0 || got[49].File != 49 {
			t.Errorf("query %q: %d files, want the first 50 in order: %+v", query, len(got), got)
		}
	}
}
