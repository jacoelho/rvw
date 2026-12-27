package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jacoelho/h"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round"
)

// The wire side of review rounds (contract revision 3): each file's round state, the earlier
// comments and their placements, the interdiff and the whitespace-only marks. round owns
// every decision; this file translates.

func stateName(st round.State) (reviewapi.RoundState, error) {
	switch st {
	case round.StateSame:
		return reviewapi.RoundSame, nil
	case round.StateChanged:
		return reviewapi.RoundChanged, nil
	case round.StateBaseChanged:
		return reviewapi.RoundBaseChanged, nil
	case round.StateChangedAndBase:
		return reviewapi.RoundChangedAndBase, nil
	case round.StateUnreviewed:
	}
	return "", fmt.Errorf("unknown round state %d", st)
}

// toRoundJSON returns file i's round state, the zero value when it is unreviewed.
func toRoundJSON(p *round.Prior, i int) (reviewapi.Round, error) {
	st, r := p.State(i)
	if st == round.StateUnreviewed {
		return reviewapi.Round{}, nil
	}
	name, err := stateName(st)
	if err != nil {
		return reviewapi.Round{}, err
	}
	return reviewapi.Round{State: name, ReviewedWs: r.Whitespace, ReviewedAt: r.At}, nil
}

// earlierStatusName returns an earlier comment's status on the wire; "" while it is pending, until
// its file is requested.
func earlierStatusName(st round.Status) (reviewapi.EarlierStatus, error) {
	switch st {
	case round.StatusPending:
		return "", nil
	case round.StatusCurrent:
		return reviewapi.EarlierCurrent, nil
	case round.StatusOutdated:
		return reviewapi.EarlierOutdated, nil
	case round.StatusUnplaced:
		return reviewapi.EarlierUnplaced, nil
	default:
		return "", fmt.Errorf("unknown earlier comment status %d", st)
	}
}

func toEarlierJSON(at time.Time, c round.PriorComment) (reviewapi.EarlierComment, error) {
	status, err := earlierStatusName(c.Status)
	if err != nil {
		return reviewapi.EarlierComment{}, err
	}
	j := reviewapi.EarlierComment{
		ID: c.ID, Author: reviewapi.Author(c.Author), Body: c.Body, At: at, Target: toTargetJSON(c.Target), Status: status,
	}
	if c.File >= 0 {
		j.File = &c.File
	}
	return j, nil
}

// placementsJSON returns the earlier line and range comments of one file as placed in the snapshot.
func placementsJSON(prior *round.Prior, placed []round.Placed) ([]reviewapi.EarlierPlacement, error) {
	out := make([]reviewapi.EarlierPlacement, 0, len(placed))
	for _, pl := range placed {
		c, ok := prior.Find(pl.ID)
		if !ok {
			return nil, fmt.Errorf("placed earlier comment %s is not listed", pl.ID)
		}
		status, err := earlierStatusName(pl.Status)
		if err != nil || status == "" {
			return nil, errors.Join(fmt.Errorf("earlier comment %s has no final status", pl.ID), err)
		}
		start, end := pl.Start, pl.End
		if pl.Status == round.StatusOutdated {
			start, end = c.Target.Lines()
		}
		j := reviewapi.EarlierPlacement{ID: pl.ID, Status: status, Side: reviewapi.Side(c.Target.Side()), Start: start, End: end}
		if pl.Quote != nil {
			j.Quote = make([]string, len(pl.Quote.Code))
			for k, l := range pl.Quote.Code {
				j.Quote[k] = strings.ToValidUTF8(l, "�")
			}
			j.QuoteNote = pl.Quote.Note()
		}
		out = append(out, j)
	}
	return out, nil
}

// fallbackName names why a file shows all its changes instead of its interdiff, "" when
// it is shown or the reason is not one the UI shows.
func fallbackName(f round.Fallback) (reviewapi.SinceUnavailable, error) {
	switch f {
	case round.NoFallback, round.FallbackNotChanged:
		return "", nil
	case round.FallbackMissing:
		return reviewapi.SinceMissing, nil
	case round.FallbackNotText:
		return reviewapi.SinceNotText, nil
	default:
		return "", fmt.Errorf("unknown since-review fallback %d", f)
	}
}

// putViewed sets or clears the viewed marks of several files at once (REQ-NAV-010), all or none.
func (s *Server) putViewed(_ context.Context, g *generation, r h.Request[reviewapi.SetViewed]) (h.Empty, error) {
	files := r.Body().Files
	if len(files) == 0 || len(files) > g.snap.FileCount() {
		return h.Empty{}, refuse(http.StatusBadRequest, fmt.Sprintf("give 1 to %d file indexes", g.snap.FileCount()))
	}
	if r.Body().Viewed {
		return h.Empty{}, s.cfg.Session.MarkViewed(files)
	}
	return h.Empty{}, s.cfg.Session.ClearViewed(files)
}

func (s *Server) putHideWhitespace(_ context.Context, _ *generation, r h.Request[reviewapi.SetHideWhitespace]) (h.Empty, error) {
	if err := s.cfg.Session.SetHideWhitespace(r.Body().Hide); err != nil {
		return h.Empty{}, err
	}
	s.arranged.Add(1)
	return h.Empty{}, nil
}

// postEarlierCopy copies earlier comment eid into the draft as comment id (REQ-CMT-011), at the
// most specific target that still applies. Repeating it returns the comment already copied.
func (s *Server) postEarlierCopy(ctx context.Context, g *generation, r h.Request[reviewapi.CopyEarlier]) (reviewapi.Comment, error) {
	c, ok := g.prior.Find(r.HTTP().PathValue("eid"))
	if !ok {
		return reviewapi.Comment{}, refuse(http.StatusNotFound, "unknown earlier comment")
	}
	if err := s.acquire(ctx); err != nil {
		return reviewapi.Comment{}, err
	}
	defer s.release()
	places, err := g.prior.StillApplies(ctx, c)
	if err != nil {
		return reviewapi.Comment{}, err
	}
	got, err := s.cfg.Session.CopyComment(ctx, r.Body().ID, c.ID, c.Author, c.Body, places...)
	if err != nil {
		return reviewapi.Comment{}, err
	}
	return toCommentJSON(got), nil
}
