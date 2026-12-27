package server

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"sort"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/lsp"
	"github.com/jacoelho/rvw/internal/outline"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

func symbolSite(loc *outline.Location, runs []source.LineRange) *reviewapi.SymbolSite {
	if loc == nil {
		return nil
	}
	for _, in := range loc.Look {
		i := sort.Search(len(runs), func(i int) bool { return runs[i].End >= in.Start })
		if i < len(runs) && runs[i].Start <= in.End {
			return &reviewapi.SymbolSite{Line: loc.Line, First: max(in.Start, runs[i].Start)}
		}
	}
	return &reviewapi.SymbolSite{Line: loc.Line, First: loc.Line}
}

// getSymbols returns file i's changed declarations. A language server may have to start for them, so
// they are not part of the file's diff.
func (s *Server) getSymbols(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	i, ok := g.fileIndex(w, q.Get("i"))
	if !ok {
		return
	}
	asked, ok := fileScope(w, q)
	if !ok {
		return
	}
	if err := s.acquire(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	defer s.release()
	d, scope, _, err := g.fileDiff(r.Context(), i, asked)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var out reviewapi.Symbols
	if g.snap.VendoredDir(i) == "" {
		out = s.changedSymbols(r.Context(), g.snap.File(i), scope, d)
	} else {
		out.Unavailable = "Vendored files are not compared."
	}
	if err := r.Context().Err(); err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeJSON(w, out)
}

func (s *Server) changedSymbols(ctx context.Context, f source.ChangedFile, scope reviewapi.FileScope, d source.FileDiff) reviewapi.Symbols {
	old, hasOld := lsp.For(language.Of(f.OldPath))
	head, hasHead := lsp.For(language.Of(f.NewPath))
	switch {
	case !hasOld && !hasHead:
		return reviewapi.Symbols{Unavailable: "Changed symbols are known only for Go, Rust and TypeScript files."}
	case f.OldPath != "" && f.NewPath != "" && old.Name() != head.Name():
		return reviewapi.Symbols{Unavailable: "This rename changes the file's language."}
	case s.cfg.NoLanguageServers:
		return reviewapi.Symbols{Unavailable: "This needs a language server, and rvw was started with --no-lsp."}
	case d.Facts.Kind == source.KindUnavailable:
		return reviewapi.Symbols{Unavailable: "A source blob is missing."}
	case !f.Regular():
		return reviewapi.Symbols{Unavailable: "Only regular files can be compared."}
	case scope == reviewapi.ScopeSince:
		return reviewapi.Symbols{Unavailable: "Show all changes to compare the snapshot."}
	case d.Facts.Kind != source.KindText:
		return reviewapi.Symbols{Unavailable: "This file has no text diff."}
	case d.Facts.Large:
		return reviewapi.Symbols{Unavailable: "A side exceeds " + source.LargeLimits + "."}
	}
	side := func(server lsp.Server, data []byte) outline.Side {
		return outline.Side{Data: data, Parse: func(data []byte) ([]outline.Symbol, error) { return server.Symbols(ctx, data) }}
	}
	diff, err := outline.Compare(ctx, side(old, d.Old), side(head, d.New))
	if err != nil {
		return reviewapi.Symbols{Unavailable: "Changed symbols are not available: " + err.Error() + "."}
	}
	out := reviewapi.Symbols{Omitted: diff.Omitted}
	remaining := iface.MaxRowBytes
	for _, c := range diff.Changes {
		entry := reviewapi.Symbol{Name: c.Name, Old: symbolSite(c.Old, d.Facts.Removed), New: symbolSite(c.New, d.Facts.Added)}
		encoded, err := json.Marshal(entry)
		if err != nil {
			return reviewapi.Symbols{Unavailable: err.Error()}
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
