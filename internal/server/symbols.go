package server

import (
	"context"
	"encoding/json/v2"
	"sort"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/language/go/declarations"
	"github.com/jacoelho/rvw/internal/source"
)

type symbolsJSON struct {
	Unavailable string       `json:"unavailable,omitzero"`
	Entries     []symbolJSON `json:"entries"`
	Omitted     int          `json:"omitted"`
}

type symbolJSON struct {
	Old    *symbolSiteJSON `json:"old,omitzero"`
	New    *symbolSiteJSON `json:"new,omitzero"`
	Name   string          `json:"name"`
	Header bool            `json:"header"`
	Body   bool            `json:"body"`
	Doc    bool            `json:"doc"`
}

type symbolSiteJSON struct {
	Header [2]int `json:"header"`
	Body   [2]int `json:"body,omitzero"`
	Doc    [2]int `json:"doc,omitzero"`
	First  int    `json:"first,omitzero"`
}

func symbolSite(loc *declarations.Location, runs []source.LineRange) *symbolSiteJSON {
	if loc == nil {
		return nil
	}
	out := &symbolSiteJSON{
		Header: [2]int{loc.Header.Start, loc.Header.End},
		Body:   [2]int{loc.Body.Start, loc.Body.End},
		Doc:    [2]int{loc.Doc.Start, loc.Doc.End},
	}
	i := sort.Search(len(runs), func(i int) bool { return runs[i].End >= loc.Body.Start })
	if i < len(runs) && runs[i].Start <= loc.Body.End {
		out.First = max(loc.Body.Start, runs[i].Start)
	}
	return out
}

func changedSymbols(ctx context.Context, f source.ChangedFile, scope fileScope, d source.FileDiff) *symbolsJSON {
	old, head := language.Of(f.OldPath) == language.Go, language.Of(f.NewPath) == language.Go
	switch {
	case f.OldPath != "" && !old, f.NewPath != "" && !head:
		return &symbolsJSON{Unavailable: "This rename crosses the .go file boundary."}
	case d.Facts.Kind == source.KindUnavailable:
		return &symbolsJSON{Unavailable: "A source blob is missing."}
	case !f.Regular():
		return &symbolsJSON{Unavailable: "Only regular files can be compared."}
	case scope == scopeSince:
		return &symbolsJSON{Unavailable: "Show all changes to compare the snapshot."}
	case d.Facts.Kind != source.KindText:
		return &symbolsJSON{Unavailable: "This file has no text diff."}
	case d.Facts.Large:
		return &symbolsJSON{Unavailable: "A side exceeds " + source.LargeLimits + "."}
	}
	outline, err := declarations.Compare(ctx, d.Old, d.New)
	if err != nil {
		return &symbolsJSON{Unavailable: err.Error()}
	}
	out := &symbolsJSON{Omitted: outline.Omitted}
	remaining := iface.MaxRowBytes
	for _, c := range outline.Changes {
		entry := symbolJSON{Name: c.Name, Old: symbolSite(c.Old, d.Facts.Removed), New: symbolSite(c.New, d.Facts.Added), Header: c.Header, Body: c.Body, Doc: c.Doc}
		encoded, err := json.Marshal(entry)
		if err != nil {
			return &symbolsJSON{Unavailable: err.Error()}
		}
		if int64(len(encoded))+1 > remaining {
			out.Omitted++
			continue
		}
		remaining -= int64(len(encoded)) + 1
		out.Entries = append(out.Entries, entry)
	}
	return out
}
