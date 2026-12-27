package lsp

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jacoelho/rvw/internal/outline"
)

// The protocol's kinds of the declarations whose members are listed on their own. rust-analyzer
// reports an impl block as an object.
const (
	kindModule    = 2
	kindNamespace = 3
	kindClass     = 5
	kindInterface = 11
	kindObject    = 19
)

const kindVariable = 13

func hasMembers(kind int) bool {
	switch kind {
	case kindModule, kindNamespace, kindClass, kindInterface, kindObject:
		return true
	default:
		return false
	}
}

func (s Server) symbols(data []byte, found answer) ([]outline.Symbol, error) {
	c := collector{text: s.text(data, found.units), separator: s.separator}
	all, err := c.text.declarations(found.symbols)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.name, err)
	}
	c.add(all, "", "")
	slices.SortStableFunc(c.symbols, func(a, b outline.Symbol) int { return cmp.Compare(a.Line, b.Line) })
	return c.symbols, nil
}

// extent is the source at [start, end).
type extent struct{ start, end int }

type declaration struct {
	name, kind string
	members    []declaration
	at         extent
	statement  extent // holds at, and more for a variable whose range is bare
	nameAt     int
	ordered    bool // where the variable stands in the statement decides its value
}

// declarations places the symbols that are listed in the file.
func (t text) declarations(found []symbol) ([]declaration, error) {
	out := make([]declaration, 0, len(found))
	for i := range found {
		f := &found[i]
		at, err := t.extent(f.Range)
		if err != nil {
			return nil, err
		}
		name, err := t.extent(f.Selection)
		if err != nil {
			return nil, err
		}
		d := declaration{
			name: cmp.Or(strings.Join(strings.Fields(f.Name), " "), "(unnamed)"), kind: strconv.Itoa(f.Kind),
			at: at, statement: at, nameAt: name.start,
		}
		declares, err := t.findStatement(&d, f.around)
		if err != nil {
			return nil, err
		}
		if !declares {
			continue
		}
		if hasMembers(f.Kind) {
			if d.members, err = t.declarations(f.Children); err != nil {
				return nil, err
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// findStatement sets the innermost statement around a variable. It declares nothing when it only
// imports or exports names.
func (t text) findStatement(d *declaration, around *selection) (declares bool, err error) {
	pattern := -1
	for ; around != nil; around = around.Parent {
		e, err := t.extent(around.Range)
		if err != nil {
			return false, err
		}
		if e.start >= d.nameAt {
			continue
		}
		switch t.data[e.start] {
		case '[':
			d.ordered = true
		case '{':
			d.ordered = d.ordered || pattern >= 0 && pattern != e.start
			pattern = e.start
		}
		word, rest := firstWord(t.data[e.start:e.end])
		if len(rest) == 0 || strings.IndexByte(":,=!", rest[0]) >= 0 {
			continue // the word is a property or a variable
		}
		switch word {
		case "import":
			return false, nil
		case "export":
			if next, after := firstWord(rest); next == "type" {
				rest = after
			}
			d.statement = e
			return len(rest) == 0 || rest[0] != '{' && rest[0] != '*', nil
		case "const", "let", "var", "declare", "using", "await":
			d.statement = e
			return true, nil
		}
	}
	return true, nil
}

func firstWord(source []byte) (word string, rest []byte) {
	n := bytes.IndexFunc(source, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '$' })
	if n < 0 {
		n = len(source)
	}
	return string(source[:n]), bytes.TrimSpace(source[n:])
}

type collector struct {
	separator string
	symbols   []outline.Symbol
	text      text
}

// add lists declarations. Those with one name are told apart by the lines that introduce them and
// the declarations around them, such as the attributes of two impl blocks.
func (c *collector) add(all []declaration, prefix, qualifier string) {
	declared := make(map[extent][]extent)
	for i := range all {
		if d := &all[i]; d.statement != d.at {
			listed := declared[d.statement]
			if !d.ordered {
				listed = append(listed, d.at)
			}
			declared[d.statement] = listed
		}
	}
	// A digest, because a statement can hold many variables and a long value.
	around := make(map[extent][]byte, len(declared))
	for statement, variables := range declared {
		sum := sha256.Sum256(c.text.without(statement, variables))
		around[statement] = sum[:]
	}
	for i := range all {
		d := &all[i]
		members := make([]extent, len(d.members))
		for j := range d.members {
			members[j] = d.members[j].statement
		}
		full := prefix + d.name
		introduced := qualifier + "\x00" + c.text.introduction(d.at, d.nameAt)
		look := c.text.linesBetween(d.at, members)
		if d.statement != d.at {
			look = append(look, c.text.linesBetween(d.statement, nil)...)
		}
		c.symbols = append(c.symbols, outline.Symbol{
			Name: full, Kind: d.kind, Qualifier: introduced,
			Source: slices.Concat(around[d.statement], c.text.without(d.at, members)),
			Line:   c.text.line(d.nameAt), Look: look,
		})
		c.add(d.members, full+c.separator, introduced)
	}
}

// without returns the source at an extent without some parts of it, which are listed themselves. The
// space and commas next to them go too, so that adding a part changes nothing here.
func (t text) without(whole extent, parts []extent) []byte {
	const between = " \t\r\n,"
	parts = slices.SortedFunc(slices.Values(parts), func(a, b extent) int { return cmp.Compare(a.start, b.start) })
	var out []byte
	start := whole.start
	for _, p := range parts {
		if p.start > start {
			out = append(out, bytes.Trim(t.data[start:min(p.start, whole.end)], between)...)
		}
		start = max(start, min(p.end, whole.end))
	}
	return append(out, bytes.Trim(t.data[start:whole.end], between)...)
}

// linesBetween returns the lines of an extent that hold none of some parts of it.
func (t text) linesBetween(whole extent, parts []extent) []outline.Span {
	parts = slices.SortedFunc(slices.Values(parts), func(a, b extent) int { return cmp.Compare(a.start, b.start) })
	out := make([]outline.Span, 0, len(parts)+1)
	next, last := t.line(whole.start), t.line(max(whole.start, whole.end-1))
	for _, p := range parts {
		if first := t.line(p.start); first > next {
			out = append(out, outline.Span{Start: next, End: first - 1})
		}
		next = max(next, t.line(max(p.start, p.end-1))+1)
	}
	if next <= last {
		out = append(out, outline.Span{Start: next, End: last})
	}
	return out
}

// text maps the server's positions to the file. Git ends a line only at LF.
type text struct {
	data   []byte
	starts []int  // of the server's lines, in its units
	wide   []wide // the characters that the server does not count in bytes
	breaks []int  // the LFs
	units  int    // in the file
}

// wide is a character that has more bytes than units.
type wide struct {
	end   int // in units
	extra int // bytes more than units, up to its end
}

func (s Server) text(data []byte, units func(rune) int) text {
	t := text{data: data, starts: []int{0}}
	for i, r := range string(data) {
		n, size := units(r), utf8.RuneLen(r)
		t.units += n
		if n != size {
			t.wide = append(t.wide, wide{end: t.units, extra: i + size - t.units})
		}
		if r == '\n' {
			t.breaks = append(t.breaks, i)
		}
		if r == '\n' || s.loneCR && r == '\r' && (i+1 == len(data) || data[i+1] != '\n') {
			t.starts = append(t.starts, t.units)
		}
	}
	return t
}

// offset returns the byte offset of a position, or a negative number when it is not in the file.
func (t text) offset(p position) int {
	if p.Line < 0 || p.Line >= len(t.starts) || p.Character < 0 || p.Character > t.units-t.starts[p.Line] {
		return -1
	}
	at := t.starts[p.Line] + p.Character
	if n := sort.Search(len(t.wide), func(i int) bool { return t.wide[i].end > at }); n > 0 {
		at += t.wide[n-1].extra
	}
	return at
}

// position returns the server's position of a byte offset.
func (t text) position(at int, units func(rune) int) position {
	moved := 0
	for _, r := range string(t.data[:at]) {
		moved += units(r)
	}
	line := sort.SearchInts(t.starts, moved+1) - 1
	return position{Line: line, Character: moved - t.starts[line]}
}

func (t text) extent(s span) (extent, error) {
	start, end := t.offset(s.Start), t.offset(s.End)
	if start < 0 || end < start {
		return extent{}, fmt.Errorf("the range %d:%d-%d:%d is not in the file", s.Start.Line, s.Start.Character, s.End.Line, s.End.Character)
	}
	return extent{start, end}, nil
}

// line returns the number of the Git line that holds an offset, from 1.
func (t text) line(at int) int {
	n, _ := slices.BinarySearch(t.breaks, at)
	return n + 1
}

// introduction returns the source of the declaration at an extent, without comments before it, up to
// the end of the line with the name, or to what may start its body or value before that.
func (t text) introduction(at extent, name int) string {
	end := max(at.end, name)
	if n := bytes.IndexAny(t.data[name:end], "\n{="); n >= 0 {
		end = name + n
	}
	return withoutComments(string(t.data[min(at.start, end):end]))
}

// withoutComments drops the comments that start a line.
func withoutComments(source string) string {
	var out strings.Builder
	for source != "" {
		source = strings.TrimSpace(source)
		end := "\n"
		if strings.HasPrefix(source, "/*") {
			end = "*/"
		}
		line, rest, _ := strings.Cut(source, end)
		if !strings.HasPrefix(line, "//") && !strings.HasPrefix(line, "/*") {
			out.WriteString(line + "\n")
		}
		source = rest
	}
	return out.String()
}
