package server

import (
	"context"
	"encoding/json/v2"
	"sort"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/language/go/declarations"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

func symbolSite(loc *declarations.Location, runs []source.LineRange) *reviewapi.SymbolSite {
	if loc == nil {
		return nil
	}
	out := &reviewapi.SymbolSite{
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

func changedSymbols(ctx context.Context, f source.ChangedFile, scope reviewapi.FileScope, d source.FileDiff) *reviewapi.Symbols {
	old, head := language.Of(f.OldPath) == language.Go, language.Of(f.NewPath) == language.Go
	switch {
	case f.OldPath != "" && !old, f.NewPath != "" && !head:
		return &reviewapi.Symbols{Unavailable: "This rename crosses the .go file boundary."}
	case d.Facts.Kind == source.KindUnavailable:
		return &reviewapi.Symbols{Unavailable: "A source blob is missing."}
	case !f.Regular():
		return &reviewapi.Symbols{Unavailable: "Only regular files can be compared."}
	case scope == reviewapi.ScopeSince:
		return &reviewapi.Symbols{Unavailable: "Show all changes to compare the snapshot."}
	case d.Facts.Kind != source.KindText:
		return &reviewapi.Symbols{Unavailable: "This file has no text diff."}
	case d.Facts.Large:
		return &reviewapi.Symbols{Unavailable: "A side exceeds " + source.LargeLimits + "."}
	}
	outline, err := declarations.Compare(ctx, d.Old, d.New)
	if err != nil {
		return &reviewapi.Symbols{Unavailable: err.Error()}
	}
	out := &reviewapi.Symbols{Omitted: outline.Omitted}
	remaining := iface.MaxRowBytes
	for _, c := range outline.Changes {
		entry := reviewapi.Symbol{Name: c.Name, Old: symbolSite(c.Old, d.Facts.Removed), New: symbolSite(c.New, d.Facts.Added), Header: c.Header, Body: c.Body, Doc: c.Doc}
		encoded, err := json.Marshal(entry)
		if err != nil {
			return &reviewapi.Symbols{Unavailable: err.Error()}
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
