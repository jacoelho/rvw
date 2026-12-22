// Package arrangement decides where the changed-file list shows each file and in which order: the
// agent's review steps, the directory tree, vendored directories, generated files and the round
// groups (REQ-NAV-011, REQ-NAV-013, REQ-NAV-008).
package arrangement

import (
	"strconv"
	"strings"
)

// File is the facts that place one changed file. Its place in the list given to Arrange is its
// file index.
type File struct {
	// Path is the path shown; OldPath, which may equal it, is matched by a filter too.
	Path    string
	OldPath string
	// VendoredDir is the vendored directory Path is in, or "".
	VendoredDir string
	Generated   bool
	// WhitespaceHidden reports that the file changes only whitespace and that whitespace is hidden.
	WhitespaceHidden  bool
	ReviewedUnchanged bool
	// Commented keeps the file out of the round groups.
	Commented bool
}

// Step is a review step: a title and the indexes of its files, in the agent's order.
type Step struct {
	Title string
	Files []int
}

// Kind says what a row is.
type Kind string

// The row kinds.
const (
	KindStep      Kind = "step"
	KindOther     Kind = "other" // the heading over the files outside every step
	KindDir       Kind = "dir"
	KindVendored  Kind = "vendored"
	KindGenerated Kind = "generated"
	KindRound     Kind = "round"
	KindFile      Kind = "file"
)

// Row is one row of the list. The rows after it that are deeper are inside it.
type Row struct {
	Kind Kind
	// Key identifies the row in its list, and the same group in a list made with another filter.
	Key   string
	Label string
	Depth int
	// Index is the file index of a file row and the step index of a step row.
	Index int
	// Count is the number of files inside the row, at any depth.
	Count int
	// Collapsed reports that the row starts collapsed.
	Collapsed bool
}

// Arrange lists every row, top to bottom, for the files whose path or old path contains filter,
// ignoring case. A step shows only files that no group of rvw's takes; without steps the list is
// the tree. A filter leaves every row expanded, so that its matches show.
func Arrange(files []File, steps []Step, filter string) []Row {
	l := list{files: files, filtered: filter != ""}
	filter = strings.ToLower(filter)
	groups := make([]grouping, len(files))
	for i, f := range files {
		groups[i] = groupOf(f)
		if !strings.Contains(strings.ToLower(f.Path), filter) && !strings.Contains(strings.ToLower(f.OldPath), filter) {
			groups[i] = hidden
		}
	}
	for k, s := range steps {
		l.step(k, s, groups)
	}
	inTree, reviewed, whitespace := &dir{}, &dir{}, &dir{}
	for i, f := range files {
		switch groups[i] {
		case hidden:
		case reviewedUnchanged:
			f.Generated = false // a round group lists its generated files among the others
			reviewed.add(i, f)
		case whitespaceOnly:
			whitespace.add(i, f)
		case plain, vendored, generated:
			inTree.add(i, f)
		}
	}
	if len(l.rows) > 0 && inTree.count > 0 {
		l.rows = append(l.rows, Row{Kind: KindOther, Key: "other", Label: "Other changes"})
	}
	l.dir(inTree, 0, "tree")
	l.round("reviewed", "Reviewed, unchanged", reviewed)
	l.round("whitespace", "Whitespace only", whitespace)
	return l.rows
}

// Order returns the file indexes of rows, top to bottom.
func Order(rows []Row) []int {
	order := []int{}
	for _, r := range rows {
		if r.Kind == KindFile {
			order = append(order, r.Index)
		}
	}
	return order
}

type grouping uint8

const (
	plain grouping = iota
	vendored
	generated
	reviewedUnchanged
	whitespaceOnly
	hidden // left out by the filter, or already shown by a step
)

// groupOf is the one precedence rule of rvw's groups.
func groupOf(f File) grouping {
	switch {
	case f.VendoredDir != "":
		return vendored
	case f.Commented && f.Generated:
		return generated
	case f.Commented:
		return plain
	case f.ReviewedUnchanged:
		return reviewedUnchanged
	case f.Generated:
		return generated
	case f.WhitespaceHidden:
		return whitespaceOnly
	default:
		return plain
	}
}

type dir struct {
	byName    map[string]*dir
	name      string
	path      string
	dirs      []*dir // in the order of their first files
	files     []int
	generated []int
	count     int
	vendored  bool
}

// add puts file i in its directory below d.
func (d *dir) add(i int, f File) {
	d.count++
	rest := f.Path
	for {
		name, after, ok := strings.Cut(rest, "/")
		if !ok {
			break
		}
		rest = after
		d = d.child(name)
		d.count++
		if d.path == f.VendoredDir {
			d.vendored = true
		}
	}
	if f.Generated {
		d.generated = append(d.generated, i)
	} else {
		d.files = append(d.files, i)
	}
}

func (d *dir) child(name string) *dir {
	if c, ok := d.byName[name]; ok {
		return c
	}
	c := &dir{name: name, path: name}
	if d.path != "" {
		c.path = d.path + "/" + name
	}
	if d.byName == nil {
		d.byName = map[string]*dir{}
	}
	d.byName[name] = c
	d.dirs = append(d.dirs, c)
	return c
}

// joined follows a chain of directories that hold only one directory each, and returns its end and
// the chain's label. A chain neither enters nor leaves a vendored directory.
func (d *dir) joined() (end *dir, label string) {
	label = d.name
	for !d.vendored && len(d.files) == 0 && len(d.generated) == 0 && len(d.dirs) == 1 && !d.dirs[0].vendored {
		d = d.dirs[0]
		label += "/" + d.name
	}
	return d, label
}

type list struct {
	files    []File
	rows     []Row
	filtered bool
}

// step adds the step's row and its plain files, and marks those files hidden so that no other
// part of the list shows them.
func (l *list) step(k int, s Step, groups []grouping) {
	var shown []int
	for _, i := range s.Files {
		if groups[i] == plain {
			shown = append(shown, i)
			groups[i] = hidden
		}
	}
	if len(shown) == 0 {
		return
	}
	l.rows = append(l.rows, Row{Kind: KindStep, Key: "step:" + strconv.Itoa(k), Label: s.Title, Index: k, Count: len(shown)})
	for _, i := range shown {
		l.file(i, l.files[i].Path, 1)
	}
}

// round adds a round group with its directories.
func (l *list) round(key, label string, d *dir) {
	if d.count == 0 {
		return
	}
	l.rows = append(l.rows, Row{Kind: KindRound, Key: key, Label: label, Count: d.count, Collapsed: !l.filtered})
	l.dir(d, 1, key)
}

// dir adds what d holds: its directories, its files, then its generated files' row. The part of
// the list it is in begins its rows' keys, because a directory can be in several parts.
func (l *list) dir(d *dir, depth int, part string) {
	for _, sub := range d.dirs {
		end, label := sub.joined()
		row := Row{Kind: KindDir, Key: part + ":dir:" + end.path, Label: label, Depth: depth, Count: end.count}
		if end.vendored {
			row.Kind, row.Collapsed = KindVendored, !l.filtered
		}
		l.rows = append(l.rows, row)
		l.dir(end, depth+1, part)
	}
	for _, i := range d.files {
		l.file(i, l.name(i), depth)
	}
	if len(d.generated) == 0 {
		return
	}
	l.rows = append(l.rows, Row{
		Kind: KindGenerated, Key: part + ":generated:" + d.path, Label: "generated",
		Depth: depth, Count: len(d.generated), Collapsed: !l.filtered,
	})
	for _, i := range d.generated {
		l.file(i, l.name(i), depth+1)
	}
}

func (l *list) file(i int, label string, depth int) {
	l.rows = append(l.rows, Row{Kind: KindFile, Key: "file:" + strconv.Itoa(i), Label: label, Depth: depth, Index: i})
}

func (l *list) name(i int) string {
	p := l.files[i].Path
	return p[strings.LastIndexByte(p, '/')+1:]
}
