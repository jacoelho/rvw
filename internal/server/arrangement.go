package server

import (
	"net/http"

	"github.com/jacoelho/rvw/internal/arrangement"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/source"
)

// newGeneration returns the generation of snap numbered id. It fixes which files have a comment, so a
// comment made later moves no file.
func (s *Server) newGeneration(id uint64, snap *source.Snapshot, prior *round.Prior, rd *reads, moved []review.Moved) *generation {
	g := &generation{
		id: id, snap: snap, prior: prior, reads: rd, moved: moved, commented: make([]bool, snap.FileCount()),
	}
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

// newPrior fixes which viewed marks are outdated, so a mark set later changes no diff.
func (s *Server) newPrior(snap *source.Snapshot) *round.Prior {
	return round.NewPrior(snap, s.cfg.Ledger, s.cfg.Session.Draft().Outdated)
}

func (s *Server) getArrangement(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	steps, ok := s.orderSteps(reviewapi.Order(q.Get("order")))
	if !ok {
		http.Error(w, orderRefusal, http.StatusBadRequest)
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

const orderRefusal = `order must be "agent" or "tree"`

// orderSteps returns the steps that order puts first, and false for an unknown order.
func (s *Server) orderSteps(order reviewapi.Order) (steps []arrangement.Step, ok bool) {
	switch order {
	case reviewapi.OrderAgent:
		for _, st := range s.cfg.Session.Steps() {
			steps = append(steps, arrangement.Step{Title: st.Title, Files: st.Files})
		}
		return steps, true
	case reviewapi.OrderTree:
		return nil, true
	default:
		return nil, false
	}
}

// rankLimit bounds the files of one file search.
const rankLimit = 50

// getFiles serves the file search. Equal matches keep the shown order; a request that names no
// order gets the agent's.
func (s *Server) getFiles(w http.ResponseWriter, r *http.Request, g *generation) {
	q := r.URL.Query()
	order := reviewapi.OrderAgent
	if q.Has("order") {
		order = reviewapi.Order(q.Get("order"))
	}
	steps, ok := s.orderSteps(order)
	if !ok {
		http.Error(w, orderRefusal, http.StatusBadRequest)
		return
	}
	files := s.arrangementFiles(g)
	ranked := arrangement.Rank(files, arrangement.Order(arrangement.Arrange(files, steps, "")), q.Get("q"), rankLimit)
	out := reviewapi.Files{Files: make([]reviewapi.RankedFile, len(ranked))}
	for k, m := range ranked {
		out.Files[k] = reviewapi.RankedFile{File: m.File, Old: m.OnOldPath, Ranges: m.Ranges}
	}
	s.writeJSON(w, out)
}

func (s *Server) arrangementFiles(g *generation) []arrangement.File {
	hide := s.cfg.Session.HideWhitespace()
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
