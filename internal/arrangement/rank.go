package arrangement

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Ranked is one file that a query matches.
type Ranked struct {
	// Ranges are the matched parts of the path, or of the old path when OnOldPath is set: byte
	// offsets, each a start and an exclusive end, in order and apart.
	Ranges [][2]int
	// File is the file index.
	File      int
	OnOldPath bool
}

// The weights, in priority order: a contiguous run beats a match in the file name, which beats word
// boundaries, which beat short gaps. Path length only breaks what remains.
const (
	contiguous     = 16
	inFileName     = 8
	fileNameStart  = 12
	wordStart      = 6
	lengthPenalty  = 0.001
	unreachable    = math.MinInt32
	noPredecessor  = -1
	wordSeparators = "/_-. "
)

// Rank returns the files whose path, or old path, holds query's characters in order, ignoring case:
// best first, equal scores in the given order, at most limit. order holds indexes into files. An
// empty query keeps the first limit files of order.
func Rank(files []File, order []int, query string, limit int) []Ranked {
	if query == "" {
		out := make([]Ranked, min(limit, len(order)))
		for k := range out {
			out[k].File = order[k]
		}
		return out
	}
	type scored struct {
		path      string
		positions []int
		score     float64
		file      int
		old       bool
	}
	q := lower([]rune(query))
	var found []scored
	for _, i := range order {
		f := files[i]
		positions, score, ok := match(f.Path, q)
		best := scored{file: i, path: f.Path, positions: positions, score: score}
		if f.OldPath != "" && f.OldPath != f.Path {
			if oldPositions, oldScore, oldOK := match(f.OldPath, q); oldOK && (!ok || oldScore > score) {
				best.path, best.positions, best.score, best.old, ok = f.OldPath, oldPositions, oldScore, true, true
			}
		}
		if ok {
			found = append(found, best)
		}
	}
	slices.SortStableFunc(found, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	out := make([]Ranked, min(limit, len(found)))
	for k := range out {
		out[k] = Ranked{File: found[k].file, OnOldPath: found[k].old, Ranges: joinRuns(found[k].path, found[k].positions)}
	}
	return out
}

func isSubsequence(q, s []rune) bool {
	for _, c := range s {
		if len(q) > 0 && c == q[0] {
			q = q[1:]
		}
	}
	return len(q) == 0
}

// match returns the best-scoring placement of q as a subsequence of path, as indexes of its characters. A gap's penalty is
// linear in its length, so the best predecessor across a gap is a running maximum and the search
// takes len(q) times len(path) steps.
func match(path string, q []rune) (positions []int, score float64, ok bool) {
	s := []rune(path)
	n := len(s)
	if len(q) > n {
		return nil, 0, false
	}
	lowered := lower(s)
	if !isSubsequence(q, lowered) {
		return nil, 0, false
	}
	base := 0
	for j, c := range s {
		if c == '/' {
			base = j + 1
		}
	}
	at := func(j int) int {
		sc := 1
		if startsWord(s, j) {
			sc += wordStart
		}
		if j >= base {
			sc += inFileName
		}
		if j == base {
			sc += fileNameStart
		}
		return sc
	}
	// best[j] is the best score of the characters so far with the last one at s[j].
	best := make([]int, n)
	from := make([][]int, len(q))
	for k, c := range q {
		cur, back := make([]int, n), make([]int, n)
		gapBest, gapAt := unreachable, noPredecessor
		for j := range n {
			cur[j], back[j] = unreachable, noPredecessor
			if k > 0 && j >= 2 && best[j-2] != unreachable && best[j-2]+j-2 > gapBest {
				gapBest, gapAt = best[j-2]+j-2, j-2
			}
			if lowered[j] != c {
				continue
			}
			if k == 0 {
				cur[j] = at(j)
				continue
			}
			sc := unreachable
			if j >= 1 && best[j-1] != unreachable {
				sc, back[j] = best[j-1]+contiguous, j-1
			}
			if gapAt != noPredecessor && gapBest-(j-1) > sc {
				sc, back[j] = gapBest-(j-1), gapAt
			}
			if back[j] != noPredecessor {
				cur[j] = sc + at(j)
			}
		}
		from[k], best = back, cur
	}
	end := 0
	for j, sc := range best {
		if sc > best[end] {
			end = j
		}
	}
	positions = make([]int, len(q))
	for k, j := len(q)-1, end; k >= 0; k-- {
		positions[k] = j
		j = from[k][j]
	}
	return positions, float64(best[end]) - float64(n)*lengthPenalty, true
}

// joinRuns returns the byte ranges of path that the characters at positions take.
func joinRuns(path string, positions []int) [][2]int {
	var runs [][2]int
	char := 0
	for at, r := range path {
		if len(positions) == 0 {
			break
		}
		if char == positions[0] {
			positions = positions[1:]
			end := at + utf8.RuneLen(r)
			if len(runs) > 0 && runs[len(runs)-1][1] == at {
				runs[len(runs)-1][1] = end
			} else {
				runs = append(runs, [2]int{at, end})
			}
		}
		char++
	}
	return runs
}

// lower lowercases each character alone, so positions in the result index s.
func lower(s []rune) []rune {
	out := make([]rune, len(s))
	for j, c := range s {
		out[j] = unicode.ToLower(c)
	}
	return out
}

// startsWord reports whether s[j] is at the start, after a separator, or a capital after a small
// letter.
func startsWord(s []rune, j int) bool {
	if j == 0 || strings.ContainsRune(wordSeparators, s[j-1]) {
		return true
	}
	return s[j-1] >= 'a' && s[j-1] <= 'z' && s[j] >= 'A' && s[j] <= 'Z'
}
