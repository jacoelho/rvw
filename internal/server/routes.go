package server

import (
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jacoelho/h"
	"github.com/jacoelho/h/codec"
	"github.com/jacoelho/h/problem"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

// handler returns the HTTP handler for a listener bound to addr (host:port).
func (s *Server) handler(addr string) (http.Handler, error) {
	codecs := codec.NewSet()
	// Repository content may hold invalid UTF-8, which a reply carries as U+FFFD. A request may hold none.
	if err := errors.Join(
		codecs.Decodes(codec.JSON{RejectUnknownFields: true}, jsonType),
		codecs.Encodes(codec.JSON{Options: []json.Options{jsontext.AllowInvalidUTF8(true)}}, jsonType),
	); err != nil {
		return nil, err
	}
	r, err := h.New(h.Config{
		Errors:         problem.Map(problem.Func(s.refused), problem.Func(unexpected)),
		RequestErrors:  problem.Func(malformed),
		Codecs:         codecs,
		ProblemFormats: []problem.Format{problem.Text},
		OnError:        s.logFailure,
		MaxBody:        maxRequestBody,
	})
	if err != nil {
		return nil, err
	}
	r.Use(h.Std(uncached), s.authenticated(addr))
	bound := r.Group("", h.Use(h.Std(s.unrefreshed)))
	shown := bound.Group("", h.Use(s.named, h.Std(s.slotted)))

	// Requests that read a generation's file indexes or facts, or write the draft, are bound to the
	// generation the client shows; the session document is the current one's. A question to a language server names
	// a generation but holds up no refresh. Status, cancel and presence are not bound: they work while a refresh
	// runs and from a client showing any generation.
	bound.Get("/api/session", s.getSession, h.Use(h.Std(s.opening)))
	shown.Get("/api/draft", s.about(s.getDraft))
	shown.Get("/api/arrangement", s.about(s.getArrangement))
	shown.Get("/api/files", s.about(s.getFiles))
	shown.Get("/api/file", s.about(s.getFile))
	shown.Get("/api/file/context", s.about(s.getContext))
	r.Get("/api/file/symbols", s.asking(s.getSymbols))
	r.Get("/api/file/definitions", s.asking(s.getDefinitions))
	shown.Get("/api/code", s.about(s.getCode))
	shown.Get("/api/interface/quotes", s.about(s.getInterfaceQuotes))
	shown.Get("/api/interface/derived", s.about(s.getDerived))
	shown.Get("/api/interface/derived/quotes", s.about(s.getDerivedQuotes))
	shown.Get("/api/packages", s.about(s.getPackages))
	shown.Get("/api/search", s.about(s.getSearch))
	shown.Put("/api/comments/{id}", s.about(s.putComment), h.Consumes(jsonType))
	shown.Delete("/api/comments/{id}", s.about(s.deleteComment))
	shown.Post("/api/comments/delete", s.about(s.deleteComments))
	shown.Put("/api/viewed", s.about(s.putViewed))
	shown.Put("/api/hide-whitespace", s.about(s.putHideWhitespace))
	shown.Post("/api/earlier/{eid}/copy", s.about(s.postEarlierCopy))
	shown.Put("/api/summary", s.about(s.putSummary))
	shown.Get("/api/result.md", s.about(s.getResult))
	shown.Post("/api/finish", s.about(s.postFinish), h.Use(h.Std(s.ending)))
	r.Post("/api/refresh", s.postRefresh)
	r.Post("/api/cancel", s.postCancel, h.Use(h.Std(s.ending)))
	r.Get("/api/status", s.getStatus)
	r.Handle(http.MethodGet, "/api/presence", s.getPresence)
	return r.Handler()
}

const jsonType = "application/json"

// uncached keeps every reply out of caches. It is outside the middleware that refuses requests, because the router
// drops a Cache-Control header that the refusing middleware sets itself.
func uncached(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// authenticated refuses a request for another host or without the session token. The router's own
// cross-origin check follows it; Q-44 explains the order.
func (s *Server) authenticated(addr string) h.Middleware {
	return func(next http.Handler) func(http.ResponseWriter, *http.Request) error {
		return func(w http.ResponseWriter, r *http.Request) error {
			// DNS rebinding: a web page on another name resolved to the loopback address passes the
			// cross-origin check, whose Origin comparison is against this very Host header.
			if r.Host != addr {
				return refuse(http.StatusMisdirectedRequest, "unexpected Host")
			}
			got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || s.cfg.Token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.Token)) != 1 {
				return refuse(http.StatusUnauthorized, "missing or wrong session token")
			}
			next.ServeHTTP(w, r)
			return nil
		}
	}
}

// unrefreshed serves next holding refreshMu shared, so no refresh runs until the reply is written. A
// request takes it before a file slot, never after: a refresh that waits for a search, which waits for a
// slot, holds up every request that would take refreshMu next.
func (s *Server) unrefreshed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.refreshMu.RLock()
		defer s.refreshMu.RUnlock()
		next.ServeHTTP(w, r)
	})
}

// named refuses a request that does not name the current generation, before it waits for a file slot and before
// its body is read, so a client learns that the review moved whatever else is wrong with its request.
func (s *Server) named(next http.Handler) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := s.gen.Load().requireNamedBy(r); err != nil {
			return err
		}
		next.ServeHTTP(w, r)
		return nil
	}
}

// opening serves next, which replies with the session document, and only then lets background analysis start.
func (s *Server) opening(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer s.facts.sessionServed()
		next.ServeHTTP(w, r)
	})
}

type outcomeKey struct{}

// endingReplyTimeout bounds the write of the reply that ends the session, so a client that stops reading cannot
// keep Run from returning.
const endingReplyTimeout = 30 * time.Second

// ending serves next and then ends the session with the outcome that next decided, if it did: the limit on the
// shutdown's duration must not run while the reply is written.
func (s *Server) ending(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var decided Outcome
		defer func() {
			if decided != 0 {
				s.end(decided)
			}
		}()
		decide := func(o Outcome) {
			decided = o
			if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(endingReplyTimeout)); err != nil {
				s.log.Warn("the reply that ends the session has no time limit", "err", err)
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), outcomeKey{}, decide)))
	})
}

// decide sets the outcome that ends the session once the request of ctx, served by ending, has its reply.
func decide(ctx context.Context, o Outcome) {
	if decided, ok := ctx.Value(outcomeKey{}).(func(Outcome)); ok {
		decided(o)
	}
}

type slotKey struct{}

// slotted serves next, which may take a file slot with takeSlot, and frees that slot once the reply is written.
func (s *Server) slotted(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var held bool
		defer func() {
			if held {
				<-s.slots
			}
		}()
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), slotKey{}, &held)))
	})
}

// takeSlot takes a file slot for the request of ctx, served by slotted, or returns why it could not before ctx
// ended. A handler takes it once, after its input is valid, so a refused request neither waits nor holds a slot.
// Every handler that runs git takes one, with four exceptions: Finish, which the session phase serialises
// and whose delivery must not wait behind UI reads; a refresh, beside which no slot holder runs; the
// change check, which runs one at a time and at most once per check interval; and questions to a
// language server, which have slots of their own.
func (s *Server) takeSlot(ctx context.Context) error {
	held, ok := ctx.Value(slotKey{}).(*bool)
	if !ok {
		return errors.New("the request's route has no file slot")
	}
	select {
	case s.slots <- struct{}{}:
		*held = true
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for a file slot: %w", context.Cause(ctx))
	}
}

// endpoint answers a request about g.
type endpoint[In, Out any] func(ctx context.Context, g *generation, r h.Request[In]) (Out, error)

// about serves f for the current generation. Its route is in a group that uses unrefreshed and then named, so that
// is the generation the request names.
func (s *Server) about[In, Out any](f endpoint[In, Out]) h.Endpoint[In, Out] {
	return func(ctx context.Context, r h.Request[In]) (h.Response[Out], error) {
		return s.reply(ctx, s.gen.Load(), r, f)
	}
}

func (s *Server) reply[In, Out any](ctx context.Context, g *generation, r h.Request[In], f endpoint[In, Out]) (h.Response[Out], error) {
	return h.Func(func(ctx context.Context, _ In) (Out, error) {
		out, err := f(ctx, g, r)
		return out, s.unlessEnded(ctx, err)
	})(ctx, r)
}

// asking serves f, which asks a language server, for the generation the client names. A server can take
// minutes, so neither a refresh nor the file slots wait for it: f has a slot of its own and can answer about
// a generation that a refresh replaced, whose snapshot still reads.
func (s *Server) asking[In, Out any](f endpoint[In, Out]) h.Endpoint[In, Out] {
	return func(ctx context.Context, r h.Request[In]) (h.Response[Out], error) {
		g := s.gen.Load()
		if err := g.requireNamedBy(r.HTTP()); err != nil {
			return h.Response[Out]{}, err
		}
		return s.reply(ctx, g, r, func(ctx context.Context, g *generation, r h.Request[In]) (out Out, err error) {
			select {
			case s.questions <- struct{}{}:
				defer func() { <-s.questions }()
				return f(ctx, g, r)
			case <-ctx.Done():
				return out, fmt.Errorf("wait for a language server: %w", context.Cause(ctx))
			}
		})
	}
}

const cancelled = "the request was cancelled"

// unlessEnded returns err, or a 503 with a reason when err only tells that ctx ended. The router takes a
// cancelled request for a client that went away and sends no reason, but the session's end cancels the
// requests of clients that still read their replies.
func (s *Server) unlessEnded(ctx context.Context, err error) error {
	if err == nil || ctx.Err() == nil {
		return err
	}
	if _, known := s.refused(err); known {
		return err
	}
	return refuse(http.StatusServiceUnavailable, cancelled)
}

// refuse returns an error that the router replies with status and reason.
func refuse(status int, reason string) error {
	return problem.Error(problem.Problem{Status: status, Title: reason})
}

func stale(current uint64) problem.Problem {
	return problem.Problem{
		Status: http.StatusConflict, Title: "the review moved to a new snapshot; reload",
		Header: http.Header{reviewapi.GenerationHeader: {strconv.FormatUint(current, 10)}},
	}
}

// refused maps the domain's refusals.
func (s *Server) refused(err error) (problem.Problem, bool) {
	if errors.Is(err, review.ErrRefreshed) {
		return stale(s.gen.Load().id), true
	}
	if invalid, ok := errors.AsType[*review.InvalidError](err); ok {
		return problem.Problem{Status: http.StatusUnprocessableEntity, Title: invalid.Reason}, true
	}
	_, locked := errors.AsType[*review.LockedError](err)
	var status int
	switch {
	case errors.Is(err, review.ErrEnded):
		status = http.StatusGone
	case locked, errors.Is(err, review.ErrBusy), errors.Is(err, source.ErrNoContext):
		status = http.StatusConflict
	case errors.Is(err, review.ErrCommentExists), errors.Is(err, review.ErrNoComment), errors.Is(err, review.ErrStale):
		status = http.StatusPreconditionFailed
	case errors.Is(err, source.ErrNoFile):
		status = http.StatusNotFound
	case errors.Is(err, source.ErrOutsideGap), errors.Is(err, source.ErrLarge):
		status = http.StatusUnprocessableEntity
	default:
		return problem.Problem{}, false
	}
	return problem.Problem{Status: status, Title: err.Error()}, true
}

// unexpected shows the human an error that no rule describes; logFailure logs it. The router answers a panic itself,
// without its cause.
func unexpected(err error) (problem.Problem, bool) {
	return problem.Problem{Status: http.StatusInternalServerError, Title: err.Error()}, true
}

// malformed gives the reason for a request that the router refuses.
func malformed(err error) (problem.Problem, bool) {
	if invalid, ok := errors.AsType[*h.ParamsError](err); ok {
		reasons := make([]string, len(invalid.Params))
		for i, p := range invalid.Params {
			reasons[i] = cmp.Or(p.Name, "query") + ": " + p.Err.Error()
			if errors.Is(p.Err, h.ErrMissing) {
				reasons[i] = p.Name + " is missing"
			}
		}
		return problem.Problem{Status: http.StatusBadRequest, Title: strings.Join(reasons, "; ")}, true
	}
	refusal, ok := errors.AsType[*h.RequestError](err)
	if !ok {
		return problem.Problem{}, false
	}
	p := problem.Problem{Status: refusal.Status}
	switch refusal.Status {
	case http.StatusForbidden:
		p.Title = "cross-origin request refused"
	case http.StatusRequestEntityTooLarge:
		p.Title = "request body too large"
	case http.StatusUnsupportedMediaType:
		p.Title = "Content-Type must be " + jsonType
	case http.StatusBadRequest:
		p.Title = "invalid JSON: " + refusal.Err.Error()
	default:
		return problem.Problem{}, false
	}
	return p, true
}

func (s *Server) logFailure(f h.Failure) {
	if f.Problem.Status != http.StatusInternalServerError && !f.Hidden() {
		return
	}
	log := s.log.With("method", f.Request.Method, "path", f.Request.URL.Path, "err", f.Err)
	if panicked, ok := errors.AsType[*h.PanicError](f.Err); ok {
		log = log.With("stack", string(panicked.Stack))
	}
	log.Error("request failed")
}
