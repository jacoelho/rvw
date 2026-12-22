// Package visible makes code safe to show: characters that hide or reorder the text around them, and
// the control characters a terminal would obey, become marks such as <U+202E> (REQ-DIFF-014).
// web/src/visible.ts applies the same rule on the page; both are tested against testdata/cases.json.
package visible

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Text returns text with each hidden character written as a mark. A carriage return that ends a line
// stays, as do the one variation selector and the one joiner that emoji and some scripts put after a
// character. Tabs and line feeds stay.
func Text(text string) string { return Slice(text, 0, len(text)) }

// Line is Text for one line of a file without its line feed: a final carriage return belongs to the
// line break and stays.
func Line(line string) string { return Slice(line+"\n", 0, len(line)) }

// Slice returns text[from:to], marked as Text marks it within the whole of text. The offsets are bytes
// on character boundaries.
func Slice(text string, from, to int) string {
	if !needsMark(text[from:to]) {
		return text[from:to]
	}
	var b strings.Builder
	for i := from; i < to; {
		r, size := utf8.DecodeRuneInString(text[i:to])
		switch {
		case r == utf8.RuneError:
			b.WriteRune(utf8.RuneError)
		case hidden(r) && !allowed(text, i, r):
			fmt.Fprintf(&b, "<U+%04X>", r)
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

func needsMark(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r == utf8.RuneError || hidden(r) })
}

// hidden reports whether r shows nothing or reorders the text around it.
func hidden(r rune) bool {
	switch {
	case r < 0x20:
		return r != '\t' && r != '\n'
	case r < 0x7f:
		return false
	case r <= 0x9f, r == 0x2028, r == 0x2029, 0xfff9 <= r && r <= 0xfffb:
		return true
	}
	return unicode.Is(unicode.Bidi_Control, r) || defaultIgnorable(r)
}

// defaultIgnorable reports Unicode's derived property Default_Ignorable_Code_Point, which package
// unicode does not have, by its definition in DerivedCoreProperties.txt.
func defaultIgnorable(r rune) bool {
	switch {
	case unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
		return true
	case !unicode.Is(unicode.Cf, r), unicode.In(r, unicode.White_Space, unicode.Prepended_Concatenation_Mark):
		return false
	case 0x13430 <= r && r <= 0x13440: // Egyptian hieroglyph format controls
		return false
	}
	return true
}

// allowed reports whether the hidden character r at text[i] is one that Text leaves as it is.
func allowed(text string, i int, r rune) bool {
	before := text[:i]
	switch {
	case r == '\r':
		return strings.HasPrefix(text[i+1:], "\n")
	case unicode.Is(unicode.Variation_Selector, r):
		return endsVisible(before)
	case unicode.Is(unicode.Join_Control, r):
		last, size := utf8.DecodeLastRuneInString(before)
		if unicode.Is(unicode.Variation_Selector, last) {
			before = before[:len(before)-size]
		}
		return endsVisible(before)
	}
	return false
}

// endsVisible reports whether s ends in a visible character outside ASCII.
func endsVisible(s string) bool {
	r, size := utf8.DecodeLastRuneInString(s)
	return size > 1 && !hidden(r)
}
