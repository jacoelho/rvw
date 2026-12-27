package highlight

// JSON, with the comments JSONC allows. A string followed by a colon is a key.

var jsonValues = words(`true false null`)

func scanJSON(o *out, s string, i int) {
	for i < len(s) && !o.stopped() {
		if e, ok := commentEnd(s, i); ok {
			i = o.tok(i, e, ClassComment)
			continue
		}
		c := s[i]
		switch {
		case c == '"':
			e := quoteEnd(s, i, '"', endsAtLineBreak)
			class := ClassString
			if nextIs(s, e, ':') {
				class = ClassType
			}
			i = o.tok(i, e, class)
		case isDigit(c) || c == '-' && i+1 < len(s) && isDigit(s[i+1]):
			d := i
			if c == '-' {
				d++
			}
			i = o.tok(i, numberEnd(s, d), ClassNumber)
		case isIdentStart(c):
			e := identEnd(s, i)
			if jsonValues[s[i:e]] {
				o.tok(i, e, ClassKeyword)
			}
			i = e
		default:
			i++
		}
	}
}
