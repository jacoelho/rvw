package server

import (
	"net/http"

	"github.com/jacoelho/rvw/internal/arrangement"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/source"
)

// newGeneration returns generation id of snap. The files that have a comment now keep out of the
// round groups for as long as the generation is current: a comment made later moves no file.
func (s *Server) newGeneration(id uint64, snap *source.Snapshot, rd *reads, moved []review.Moved) *generation {
	g := &generation{id: id, snap: snap, prior: round.NewPrior(snap, s.cfg.Ledger), reads: rd, moved: moved, commented: make([]bool, snap.FileCount())}
	for _, c := range s.cfg.Session.Draft().Comments {
		if c.File >= 0 {
			g.commented[c.File] = true
		}
	}
	for _, c := range g.prior.Earlier() {
		if c.File >= 0 {
			g.commented[c.File] = true
		}
	}
	return g
}

func (s *Server) getArrangement(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	var steps []arrangement.Step
	switch order := reviewapi.Order(q.Get("order")); order {
	case reviewapi.OrderAgent:
		for _, st := range s.cfg.Session.Steps() {
			steps = append(steps, arrangement.Step{Title: st.Title, Files: st.Files})
		}
	case reviewapi.OrderTree:
	default:
		http.Error(w, `order must be "agent" or "tree"`, http.StatusBadRequest)
		return
	}
	// The version is read before the facts: a fact that lands in between is in the reply, and the
	// higher counter in the next status only makes the client ask again.
	out := reviewapi.Arrangement{Version: s.arranged.Load()}
	files := s.arrangementFiles(g)
	rows := arrangement.Arrange(files, steps, "")
	out.Order = arrangement.Order(rows)
	if filter := q.Get("filter"); filter != "" {
		rows = arrangement.Arrange(files, steps, filter)
	}
	out.Rows = make([]reviewapi.ArrangementRow, len(rows))
	for k, row := range rows {
		out.Rows[k] = toRowJSON(row)
	}
	s.writeJSON(w, out)
}

func (s *Server) arrangementFiles(g *generation) []arrangement.File {
	hide := s.cfg.Session.Draft().HideWhitespace
	generated, whitespace := g.reads.facts.marks()
	files := make([]arrangement.File, g.snap.FileCount())
	for i := range files {
		f := g.snap.File(i)
		display := displayPath(f)
		st, reviewed := g.prior.State(i)
		files[i] = arrangement.File{
			Path: display(f.Path()), OldPath: display(f.OldPath), VendoredDir: display(g.snap.VendoredDir(i)),
			ReviewedUnchanged: round.Unchanged(st, reviewed.Whitespace, hide),
			Commented:         g.commented[i],
		}
	}
	for _, i := range generated {
		files[i].Generated = true
	}
	for _, i := range whitespace {
		files[i].WhitespaceHidden = hide
	}
	return files
}

func toRowJSON(r arrangement.Row) reviewapi.ArrangementRow {
	out := reviewapi.ArrangementRow{
		Kind: reviewapi.ArrangementRowKind(r.Kind), Key: r.Key, Label: r.Label, Depth: r.Depth,
		Count: r.Count, Collapsed: r.Collapsed,
	}
	switch r.Kind {
	case arrangement.KindStep:
		out.Step = &r.Index
	case arrangement.KindFile:
		out.File = &r.Index
	default:
	}
	return out
}
