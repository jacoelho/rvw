// Package highlight tokenizes source into per-line spans with hand-written scanners, one per
// language. The language list is a product decision (REQ-HL-001).
//
// Every scanner runs in time linear in its input: it reads each byte a bounded number of times,
// never backtracks, and remembers failed searches for a closing delimiter so that it does not
// repeat them. Scanners use no regular expressions. Span texts are substrings of the input, so
// output costs no copies.
package highlight

import (
	"context"
	"fmt"
	"time"

	"github.com/jacoelho/rvw/internal/language"
)

// Span is a run of one line's text with one highlight class.
type Span struct {
	Class Class
	Text  string
}

// Class is the kind of a token. Its zero value is plain text.
type Class string

// Classes sent to the UI.
const (
	ClassPlain    Class = ""
	ClassKeyword  Class = "k"
	ClassString   Class = "s"
	ClassComment  Class = "c"
	ClassNumber   Class = "m"
	ClassFunction Class = "f"
	ClassType     Class = "t"
	ClassOperator Class = "o"
)

// Budget is how long a caller lets Lines run on one side of a file.
const Budget = 2 * time.Second

// Lines tokenizes the whole of text as lang and returns one span list per line, split on LF.
// The whole text is read, since a token may span lines, but only the lines keep accepts get
// spans: keep is called with each 1-based line number, once, in increasing order, and a nil keep
// keeps every line. A line that is not kept, or is empty, has nil spans. Spans are substrings of
// text and do not alias each other; the caller may keep them.
//
// Highlighting is all or nothing: it returns nil with no error for a language it does not
// support, and an error when ctx ends first.
func Lines(ctx context.Context, lang language.ID, text string, keep func(line int) bool) ([][]Span, error) {
	if !Supports(lang) {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("highlight %s: %w", lang, err)
	}
	o := newOut(ctx, text, keep)
	scan(o, lang, text, 0, 0)
	if o.err != nil {
		return nil, fmt.Errorf("highlight %s: %w", lang, o.err)
	}
	return o.finish(), nil
}

// maxNesting bounds embedding: a Markdown fence inside a Markdown fence, and so on.
const maxNesting = 4

// Supports reports whether lang has a scanner (REQ-HL-001).
func Supports(lang language.ID) bool { return scannerOf(lang) != nil }

// scanner classes s[i:]. Scanners read no byte at or past len(s), so a caller embeds one language
// in another by passing s cut at the embedded range's end. nesting counts the embeddings around
// this one.
type scanner func(o *out, s string, i, nesting int)

// scannerOf is id's scanner, or nil for a language with none. The switch names every language, so
// adding one decides whether it is highlighted.
func scannerOf(id language.ID) scanner {
	switch id {
	case language.Go:
		return func(o *out, s string, i, _ int) { scanGo(o, s, i) }
	case language.GoTemplate:
		return func(o *out, s string, i, _ int) { scanGoTemplate(o, s, i) }
	case language.JavaScript:
		return func(o *out, s string, i, _ int) { scanJS(o, s, i, jsOptions{jsx: true}) }
	case language.TypeScript:
		return func(o *out, s string, i, _ int) { scanJS(o, s, i, jsOptions{ts: true}) }
	case language.TSX:
		return func(o *out, s string, i, _ int) { scanJS(o, s, i, jsOptions{ts: true, jsx: true}) }
	case language.Shell:
		return func(o *out, s string, i, _ int) { scanShell(o, s, i) }
	case language.Makefile:
		return func(o *out, s string, i, _ int) { scanMakefile(o, s, i) }
	case language.Markdown:
		return scanMarkdown
	case language.Rust:
		return func(o *out, s string, i, _ int) { scanRust(o, s, i) }
	case language.HCL:
		return func(o *out, s string, i, _ int) { scanHCL(o, s, i) }
	case language.JSON:
		return func(o *out, s string, i, _ int) { scanJSON(o, s, i) }
	case language.YAML:
		return func(o *out, s string, i, _ int) { scanYAML(o, s, i) }
	case language.TOML:
		return func(o *out, s string, i, _ int) { scanTOML(o, s, i) }
	case language.Python:
		return func(o *out, s string, i, _ int) { scanPython(o, s, i) }
	case language.Dockerfile:
		return func(o *out, s string, i, _ int) { scanDockerfile(o, s, i) }
	case language.CSS:
		return func(o *out, s string, i, _ int) { scanCSS(o, s, i) }
	case language.SQL:
		return func(o *out, s string, i, _ int) { scanSQL(o, s, i) }
	case language.None:
	}
	return nil
}

// scan classes s[i:] as id, a supported language; see scanner.
func scan(o *out, id language.ID, s string, i, nesting int) {
	scannerOf(id)(o, s, i, nesting)
}
