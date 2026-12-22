package reviewapi

import "time"

// Comment is a comment as the UI shows it. File is the changed-file index, null for a review
// comment. Version is the comment's entity tag: an edit sends it back in If-Match. Order is opaque:
// the UI sorts comments by comparing it element by element.
type Comment struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	ID      string   `json:"id"`
	Version int64    `json:"version"`
	Author  Author   `json:"author"`
	Target  Target   `json:"target"`
	Body    string   `json:"body"`
	File    *int     `json:"file"`
	Order   [4]int64 `json:"order"`
	// CopiedFrom is the earlier comment this one was copied from (REQ-CMT-011).
	CopiedFrom string `json:"copied_from,omitzero"`
}

// Author is who wrote a comment.
type Author string

// The authors.
const (
	Human Author = "human"
	Agent Author = "agent"
)

// Target is a comment's target as the UI shows it. Path is review's choice for the target's
// side; the UI displays it and never sends it back.
type Target struct {
	Kind  TargetKind `json:"target"`
	Path  string     `json:"path,omitzero"`
	Side  Side       `json:"side,omitzero"`
	Line  int        `json:"line,omitzero"`
	Start int        `json:"start,omitzero"`
	End   int        `json:"end,omitzero"`
}

// TargetKind is what a comment is attached to.
type TargetKind string

// The target kinds.
const (
	TargetReview TargetKind = "review"
	TargetFile   TargetKind = "file"
	TargetLine   TargetKind = "line"
	TargetRange  TargetKind = "range"
)

// Side is a side of the diff.
type Side string

// The sides.
const (
	Old Side = "old"
	New Side = "new"
)

// Moved is a comment that a refresh moved.
type Moved struct {
	ID   string `json:"id"`
	From Target `json:"from"`
	To   Target `json:"to"`
}

// CreateComment is the body of PUT /api/comments/{id} with If-None-Match: *.
type CreateComment struct {
	Target *Placement `json:"target"`
	Body   string     `json:"body"`
}

// Placement is where a client creates a comment: a changed-file index, never a path. It takes
// exactly the members its kind needs.
type Placement struct {
	File  *int       `json:"file,omitzero"`
	Line  *int       `json:"line,omitzero"`
	Start *int       `json:"start,omitzero"`
	End   *int       `json:"end,omitzero"`
	Kind  TargetKind `json:"target"`
	Side  Side       `json:"side,omitzero"`
}

// EditComment is the body of PUT /api/comments/{id} with If-Match.
type EditComment struct {
	Body string `json:"body"`
}

// DeleteComments is the body of POST /api/comments/delete.
type DeleteComments struct {
	Comments []CommentVersion `json:"comments"`
}

// CommentVersion names a comment at the version a client shows.
type CommentVersion struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}

// CopyEarlier is the body of POST /api/earlier/{eid}/copy: the ID of the comment to create.
type CopyEarlier struct {
	ID string `json:"id"`
}

// EarlierComment is an earlier comment as the session document lists it. File is the changed file
// with the comment's file key, null for a review comment or a key no file has. Status is absent
// while pending.
type EarlierComment struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	ID     string        `json:"id"`
	Author Author        `json:"author"`
	Body   string        `json:"body"`
	At     time.Time     `json:"at"`
	Target Target        `json:"target"`
	File   *int          `json:"file"`
	Status EarlierStatus `json:"status,omitzero"`
}

// EarlierStatus says whether an earlier comment's lines are still in the file.
type EarlierStatus string

// The earlier comment statuses.
const (
	EarlierCurrent  EarlierStatus = "current"
	EarlierOutdated EarlierStatus = "outdated"
	EarlierUnplaced EarlierStatus = "unplaced"
)

// EarlierPlacement is an earlier line or range comment as a file's reply places it: its placed
// lines while current, its original lines and quote while outdated.
type EarlierPlacement struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	ID        string        `json:"id"`
	Status    EarlierStatus `json:"status"`
	Side      Side          `json:"side"`
	Start     int           `json:"start"`
	End       int           `json:"end"`
	Quote     []string      `json:"quote,omitzero"`
	QuoteNote string        `json:"quote_note,omitzero"`
}

// QuoteLimits tells the Finish dialog how much of a target a quote shows, so it can size a row
// before the quote arrives, and how many IDs one quotes request takes.
type QuoteLimits struct {
	MaxLines int `json:"max_lines"`
	MaxIDs   int `json:"max_ids"`
}

// Quote is a quote as the result shows it: its code and the note on what it leaves out.
// GET /api/quotes replies with one for each comment ID.
type Quote struct {
	Note string   `json:"note,omitzero"`
	Code []string `json:"code"`
}
