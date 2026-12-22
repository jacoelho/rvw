package arrangement_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/arrangement"
)

func plain(paths ...string) []arrangement.File {
	files := make([]arrangement.File, len(paths))
	for i, p := range paths {
		files[i] = arrangement.File{Path: p, OldPath: p}
	}
	return files
}

// list draws rows one per line, indented by depth: a file as its label and index, any other row
// as its kind, label and count, with "+" when it starts collapsed.
func list(rows []arrangement.Row) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(strings.Repeat("  ", r.Depth))
		switch r.Kind {
		case arrangement.KindFile:
			fmt.Fprintf(&b, "%s #%d", r.Label, r.Index)
		case arrangement.KindOther:
			fmt.Fprintf(&b, "other %s", r.Label)
		case arrangement.KindStep:
			fmt.Fprintf(&b, "step[%d] %s (%d)", r.Index, r.Label, r.Count)
		case arrangement.KindGenerated:
			fmt.Fprintf(&b, "generated (%d)", r.Count)
		default:
			fmt.Fprintf(&b, "%s %s (%d)", r.Kind, r.Label, r.Count)
		}
		if r.Collapsed {
			b.WriteString(" +")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func TestArrange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		filter string
		want   string
		files  []arrangement.File
		steps  []arrangement.Step
	}{
		{
			name: "directories come before their parent's files, and generated files last",
			files: []arrangement.File{
				{Path: "z.go"}, {Path: "a/b.go"}, {Path: "a/gen.go", Generated: true}, {Path: "a/c.go"},
			},
			want: `
dir a (3)
  b.go #1
  c.go #3
  generated (1) +
    gen.go #2
z.go #0
`,
		},
		{
			name:  "a chain of single directories is one row, up to a directory with a file",
			files: plain("a/b/c/x.go", "d/e/x.go", "d/y.go"),
			want: `
dir a/b/c (1)
  x.go #0
dir d (2)
  dir e (1)
    x.go #1
  y.go #2
`,
		},
		{
			name: "a vendored directory is a row of its own",
			files: []arrangement.File{
				{Path: "app/vendor/lib/x.go", VendoredDir: "app/vendor"},
				{Path: "app/vendor/lib/gen.go", VendoredDir: "app/vendor", Generated: true, ReviewedUnchanged: true},
			},
			want: `
dir app (2)
  vendored vendor (2) +
    dir lib (2)
      x.go #0
      generated (1) +
        gen.go #1
`,
		},
		{
			name:  "steps come first in the agent's order, then the tree of the rest",
			files: plain("a.go", "b.go", "c.go", "d/e.go"),
			steps: []arrangement.Step{{Title: "Callers", Files: []int{2, 0}}, {Title: "Type", Files: []int{3}}},
			want: `
step[0] Callers (2)
  c.go #2
  a.go #0
step[1] Type (1)
  d/e.go #3
other Other changes
b.go #1
`,
		},
		{
			name: "rvw's groups win over a step, and a step left without files is not shown",
			files: []arrangement.File{
				{Path: "v/x.go", VendoredDir: "v"},
				{Path: "gen.go", Generated: true},
				{Path: "a/rev.go", ReviewedUnchanged: true, Generated: true},
				{Path: "ws.go", WhitespaceHidden: true},
				{Path: "plain.go"},
			},
			steps: []arrangement.Step{{Title: "Grouped", Files: []int{0, 1, 2, 3}}, {Title: "Plain", Files: []int{4}}},
			want: `
step[1] Plain (1)
  plain.go #4
other Other changes
vendored v (1) +
  x.go #0
generated (1) +
  gen.go #1
round Reviewed, unchanged (1) +
  dir a (1)
    rev.go #2
round Whitespace only (1) +
  ws.go #3
`,
		},
		{
			name: "a commented file stays out of the round groups",
			files: []arrangement.File{
				{Path: "rev.go", ReviewedUnchanged: true, Commented: true},
				{Path: "gen.go", ReviewedUnchanged: true, Generated: true, Commented: true},
				{Path: "ws.go", WhitespaceHidden: true, Commented: true},
			},
			steps: []arrangement.Step{{Title: "S", Files: []int{0, 1}}},
			want: `
step[0] S (1)
  rev.go #0
other Other changes
ws.go #2
generated (1) +
  gen.go #1
`,
		},
		{
			name:   "a filter matches the path or the old path, ignoring case, and expands every row",
			filter: "API",
			files: []arrangement.File{
				{Path: "api/a.go", OldPath: "api/a.go"},
				{Path: "web/b.go", OldPath: "Api/b.go"},
				{Path: "web/c.go", OldPath: "web/c.go"},
				{Path: "vendor/api.go", VendoredDir: "vendor"},
				{Path: "api/r.go", ReviewedUnchanged: true},
			},
			steps: []arrangement.Step{{Title: "Web", Files: []int{2}}, {Title: "API", Files: []int{1, 0}}},
			want: `
step[1] API (2)
  web/b.go #1
  api/a.go #0
other Other changes
vendored vendor (1)
  api.go #3
round Reviewed, unchanged (1)
  dir api (1)
    r.go #4
`,
		},
		{name: "no files", want: "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := "\n" + list(arrangement.Arrange(tt.files, tt.steps, tt.filter))
			if got != tt.want {
				t.Errorf("rows:%s\nwant:%s", got, tt.want)
			}
		})
	}
}

func TestKeysAreUniqueAndKeptUnderAFilter(t *testing.T) {
	t.Parallel()
	files := []arrangement.File{
		{Path: "a/x.go"},
		{Path: "a/gen.go", Generated: true},
		{Path: "a/rev.go", ReviewedUnchanged: true},
		{Path: "a/ws.go", WhitespaceHidden: true},
		{Path: "vendor/v.go", VendoredDir: "vendor"},
		{Path: "step.go"},
	}
	steps := []arrangement.Step{{Title: "S", Files: []int{5}}}
	all := map[string]arrangement.Kind{}
	for _, r := range arrangement.Arrange(files, steps, "") {
		if _, ok := all[r.Key]; ok {
			t.Errorf("two rows have key %q", r.Key)
		}
		all[r.Key] = r.Kind
	}
	for _, r := range arrangement.Arrange(files, steps, ".go") {
		if all[r.Key] != r.Kind {
			t.Errorf("%s row %q has key %q under a filter, which names no such row without it", r.Kind, r.Label, r.Key)
		}
	}
}

func TestOrderHasEveryFileOnce(t *testing.T) {
	t.Parallel()
	files := plain("a.go", "b/c.go", "b/d.go", "gen.go", "rev.go")
	files[3].Generated = true
	files[4].ReviewedUnchanged = true
	order := arrangement.Order(arrangement.Arrange(files, []arrangement.Step{{Title: "S", Files: []int{2, 3, 4}}}, ""))
	if want := []int{2, 1, 0, 3, 4}; !slices.Equal(order, want) {
		t.Errorf("order %v, want %v", order, want)
	}
}
