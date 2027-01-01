package review

import (
	"context"
	"iter"
	"maps"
	"strings"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/worddiff"
)

type quotePlan struct {
	blocks map[quoteBlock][]quoteWindow
	spans  []quoteSpan
	quotes []*QuotedRange
	lines  int
}

type quoteBlock struct {
	old, added quoteSpan
}

type quoteWindow struct {
	old, added *QuotedRange
}

func (p *quotePlan) side(side Side, r *iface.Range) *QuotedRange {
	if r == nil || r.Marks == nil {
		return nil
	}
	q := &QuotedRange{Range: r}
	p.spans = append(p.spans, quoteSpan{side: side, file: r.Marks.File, lines: QuoteRange(r.Lines.Start, r.Lines.End)})
	p.quotes = append(p.quotes, q)
	return q
}

func (p *quotePlan) add(before, after *iface.Range) (*QuotedRange, *QuotedRange) {
	a, b := p.side(Old, before), p.side(New, after)
	if a == nil || b == nil || a.Marks.File != b.Marks.File {
		return a, b
	}
	if p.blocks == nil {
		p.blocks = make(map[quoteBlock][]quoteWindow)
	}
	// Removals and additions between the same unchanged lines form one patch block.
	old := maps.Collect(runsByContext(a.Marks))
	for at, run := range runsByContext(b.Marks) {
		beforeRun, ok := old[at]
		if !ok {
			continue
		}
		block := quoteBlock{
			old:   quoteSpan{side: Old, file: a.Marks.File, lines: beforeRun},
			added: quoteSpan{side: New, file: b.Marks.File, lines: run},
		}
		if _, exists := p.blocks[block]; !exists {
			n := beforeRun.End - beforeRun.Start + 1 + run.End - run.Start + 1
			if n > worddiff.MaxLines-p.lines {
				continue
			}
			p.lines += n
		}
		p.blocks[block] = append(p.blocks[block], quoteWindow{old: a, added: b})
	}
	return a, b
}

func runsByContext(m *iface.Marks) iter.Seq2[int, source.LineRange] {
	return func(yield func(int, source.LineRange) bool) {
		at := m.ContextBefore
		for k, run := range m.Runs {
			switch {
			case run.Start == 0:
				at++
			case k == 0 || run != m.Runs[k-1]:
				if !yield(at, run) {
					return
				}
			}
		}
	}
}

func (p *quotePlan) read(ctx context.Context, snap *source.Snapshot) error {
	keep := QuoteKeep
	if len(p.blocks) > 0 {
		keep = worddiff.MaxBytes + 1
	}
	for block := range p.blocks {
		p.spans = append(p.spans, block.old, block.added)
	}
	lines, err := readSpans(ctx, snap, p.spans, keep)
	if err != nil {
		return err
	}
	for k, q := range p.quotes {
		q.Quote = CutQuote(q.Lines.Start, q.Lines.End, lines[p.spans[k]])
		q.Words = make([][]worddiff.Range, len(q.Code))
		for i, line := range q.Code {
			q.Code[i] = strings.ToValidUTF8(line, "�")
		}
	}
	for block, windows := range p.blocks {
		pairs := worddiff.Align(ctx, runText(lines[block.old]), runText(lines[block.added]))
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, w := range windows {
			w.project(block, pairs)
		}
	}
	return nil
}

func (w quoteWindow) project(block quoteBlock, pairs []worddiff.Pair) {
	for _, pair := range pairs {
		i := block.old.lines.Start + pair.Old - w.old.Lines.Start
		j := block.added.lines.Start + pair.New - w.added.Lines.Start
		if i >= 0 && i < len(w.old.Code) && j >= 0 && j < len(w.added.Code) {
			w.old.Words[i] = clipWords(pair.OldWords, len(w.old.Code[i]))
			w.added.Words[j] = clipWords(pair.NewWords, len(w.added.Code[j]))
		}
	}
}

func runText(lines []source.SideLine) []string {
	text := make([]string, len(lines))
	for i, l := range lines {
		text[i] = l.Text
	}
	return text
}

func clipWords(words []worddiff.Range, limit int) []worddiff.Range {
	var out []worddiff.Range
	for _, word := range words {
		if word[0] >= limit {
			break
		}
		out = append(out, worddiff.Range{word[0], min(word[1], limit)})
	}
	return out
}
