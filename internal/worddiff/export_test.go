package worddiff

func Diff(a, b string) (ra, rb []Range, ok bool) { return changes(tokens(a), tokens(b)) }
