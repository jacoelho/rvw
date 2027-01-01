package worddiff

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxLines bounds the traceback matrix to 2048² bytes, including asymmetric replacements.
const MaxLines = 4096

// MaxBytes bounds the raw input examined for one line before invalid UTF-8 is replaced.
const MaxBytes = MaxChars * utf8.UTFMax

// Pair refers to zero-based positions in the deletion and addition sequences.
type Pair struct {
	OldWords, NewWords []Range
	Old, New           int
}

const signatureWords = 32

type candidate struct {
	lead   string
	tokens []string
	words  []string
	blank  int
}

func prepare(raw string, blank int) candidate {
	if len(raw) > MaxBytes {
		return candidate{}
	}
	line := strings.ToValidUTF8(raw, "\uFFFD")
	if utf8.RuneCountInString(line) > MaxChars {
		return candidate{}
	}
	ts := tokens(line)
	words := make([]string, 0, min(signatureWords, len(ts)))
	var lead string
	count, end := 0, 0
	for _, t := range ts {
		end += len(t)
		r, _ := utf8.DecodeRuneInString(t)
		if class(r) == word || unicode.Is(unicode.So, r) {
			// Keep both ends of long lines, which often share a generated prefix.
			if count < signatureWords {
				words = append(words, t)
			} else {
				const half = signatureWords / 2
				words[half+count%half] = t
			}
			count++
			if count == 2 {
				lead = strings.TrimSpace(line[:end])
			}
		}
	}
	slices.Sort(words)
	return candidate{tokens: ts, words: slices.Compact(words), lead: lead, blank: blank}
}

func candidates(ctx context.Context, lines []string) []candidate {
	out := make([]candidate, len(lines))
	blank := -1
	for i, raw := range lines {
		if ctx.Err() != nil {
			return nil
		}
		if len(raw) <= MaxBytes && strings.TrimSpace(raw) == "" {
			blank = i
		}
		out[i] = prepare(raw, blank)
	}
	return out
}

type evidence struct {
	common      int
	distinctive bool
}

// votes counts distinct shared words. A common word votes only for its nearest
// occurrences so repeated boilerplate cannot generate a quadratic list of candidates.
func votes(shared []evidence, index map[string][]int, words []string, i int) {
	clear(shared)
	for _, w := range words {
		js := index[w]
		const limit = 32
		if len(js) > limit {
			pos, _ := slices.BinarySearch(js, i)
			start := max(0, min(pos-limit/2, len(js)-limit))
			js = js[start : start+limit]
		}
		for _, j := range js {
			shared[j].common++
			if len(js) <= 2 {
				shared[j].distinctive = true
			}
		}
	}
}

const (
	skipOld byte = iota
	skipNew
	match
	rejected
)

// Repeated words in tags and boilerplate are weak evidence across a blank line.
// Only gaps between the competing positions matter, so an earlier inserted
// paragraph does not change scores throughout the rest of the block.
func (e evidence) score(old, next *candidate, i, j int) int {
	delta := len(old.tokens) - len(next.tokens)
	if delta < -maxEdits || delta > maxEdits {
		return 0
	}
	score := 200 * e.common / (len(old.words) + len(next.words))
	sameLead := old.lead != "" && old.lead == next.lead
	if score < 33 || score < 40 && !sameLead {
		return 0
	}
	if (old.blank >= j || next.blank >= i) && score < 67 && !sameLead && !e.distinctive {
		return 0
	}
	return score * score
}

// Each cell chooses the best increasing sequence ending within the two prefixes.
// A squared Dice score favours one strong match over two weak ones. Ties keep
// the earlier match, so adding repeated lines at the end doesn't move a pair.
func alignRow(path []byte, best []int, shared []evidence, i int, old *candidate, added []candidate) {
	diagonal := 0
	for j := range added {
		excluded := path[j] == rejected
		path[j] = skipOld
		above := best[j+1]
		if best[j] > above {
			best[j+1], path[j] = best[j], skipNew
		}
		if !excluded && shared[j].common > 0 {
			score := shared[j].score(old, &added[j], i, j)
			if v := diagonal + score; v > best[j+1] {
				best[j+1], path[j] = v, match
			}
		}
		diagonal = above
	}
}

// Align returns noncrossing matches within one Git replacement block. Unmatched
// lines stay on their own side. On cancellation the caller discards the request.
func Align(ctx context.Context, old, added []string) []Pair {
	n, m := len(old), len(added)
	if n == 0 || m == 0 || n+m > MaxLines {
		return nil
	}
	a, b := candidates(ctx, old), candidates(ctx, added)
	if ctx.Err() != nil {
		return nil
	}
	index := make(map[string][]int)
	for j := range b {
		for _, w := range b[j].words {
			index[w] = append(index[w], j)
		}
	}
	path := make([]byte, n*m)
	best, shared := make([]int, m+1), make([]evidence, m)
	// A rewrite can win a match on shared words but exceed the edit limit.
	// Reuse the matrix once, excluding those winners so their peers are free.
	for pass := 0; ; pass++ {
		clear(best)
		for i := range a {
			if ctx.Err() != nil {
				return nil
			}
			votes(shared, index, a[i].words, i)
			alignRow(path[i*m:(i+1)*m], best, shared, i, &a[i], b)
		}
		pairs, lost := trace(ctx, path, a, b)
		if !lost || pass == 1 {
			return pairs
		}
	}
}

func trace(ctx context.Context, path []byte, a, b []candidate) ([]Pair, bool) {
	n, m := len(a), len(b)
	lost := false
	var pairs []Pair
	for i, j := n-1, m-1; i >= 0 && j >= 0; {
		switch path[i*m+j] {
		case skipOld:
			i--
		case skipNew:
			j--
		case match:
			if ctx.Err() != nil {
				return nil, false
			}
			if left, right, ok := changes(a[i].tokens, b[j].tokens); ok {
				pairs = append(pairs, Pair{Old: i, New: j, OldWords: left, NewWords: right})
			} else {
				path[i*m+j] = rejected
				lost = true
			}
			i--
			j--
		}
	}
	slices.Reverse(pairs)
	return pairs, lost
}
