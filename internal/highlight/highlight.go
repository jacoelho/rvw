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

	"github.com/jacoelho/rvw/internal/language"
)

// Span is a run of one line's text with one highlight class. Class "" is plain text.
type Span struct {
	Class string
	Text  string
}

// Classes sent to the UI. They are CSS class suffixes.
const (
	ClassKeyword  = "k"
	ClassString   = "s"
	ClassComment  = "c"
	ClassNumber   = "m"
	ClassFunction = "f"
	ClassType     = "t"
	ClassOperator = "o"
)

// Lines tokenizes the whole of text as lang and returns one span list per line, split on LF.
// The whole text is read, since a token may span lines, but only the lines keep accepts get
// spans: keep is called with each 1-based line number, once, in increasing order, and a nil keep
// keeps every line. A line that is not kept, or is empty, has nil spans. Spans are substrings of
// text and do not alias each other; the caller may keep them.
//
// Highlighting is all or nothing: it returns nil with no error for language.None, and an
// error when ctx ends first.
func Lines(ctx context.Context, lang language.ID, text string, keep func(line int) bool) ([][]Span, error) {
	if lang == language.None {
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

// scan classes s[i:] as id. Scanners read no byte at or past len(s), so a caller embeds one
// language in another by passing s cut at the embedded range's end. nesting counts the
// embeddings around this one.
func scan(o *out, id language.ID, s string, i, nesting int) {
	switch id {
	case language.Go:
		scanGo(o, s, i)
	case language.GoTemplate:
		scanGoTemplate(o, s, i)
	case language.JavaScript:
		scanJS(o, s, i, jsOptions{jsx: true})
	case language.TypeScript:
		scanJS(o, s, i, jsOptions{ts: true})
	case language.TSX:
		scanJS(o, s, i, jsOptions{ts: true, jsx: true})
	case language.Shell:
		scanShell(o, s, i)
	case language.Makefile:
		scanMakefile(o, s, i)
	case language.Markdown:
		scanMarkdown(o, s, i, nesting)
	case language.Rust:
		scanRust(o, s, i)
	case language.HCL:
		scanHCL(o, s, i)
	case language.JSON:
		scanJSON(o, s, i)
	case language.YAML:
		scanYAML(o, s, i)
	case language.TOML:
		scanTOML(o, s, i)
	case language.Python:
		scanPython(o, s, i)
	case language.Dockerfile:
		scanDockerfile(o, s, i)
	case language.CSS:
		scanCSS(o, s, i)
	case language.SQL:
		scanSQL(o, s, i)
	case language.None:
	}
}
