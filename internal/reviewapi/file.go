package reviewapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/worddiff"
)

// FileDiff is the reply of GET /api/file.
type FileDiff struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Kind        FileKind  `json:"kind"`
	Large       bool      `json:"large"`
	Highlighted bool      `json:"highlighted"`
	Old         FileSide  `json:"old"`
	New         FileSide  `json:"new"`
	Hunks       []Hunk    `json:"hunks"`
	Count       FileCount `json:"count"`
	GapAfter    *Gap      `json:"gap_after,omitzero"`
	// Scope is ScopeSince when Hunks are the interdiff, else ScopeAll.
	Scope            FileScope        `json:"scope"`
	SinceUnavailable SinceUnavailable `json:"since_unavailable,omitzero"`
	// WsOnly has one entry per hunk; present only when asked for and computed.
	WsOnly     []bool             `json:"ws_only,omitzero"`
	SinceAdded [][2]int           `json:"since_added,omitzero"`
	Earlier    []EarlierPlacement `json:"earlier"`
}

// FileKind says how a file's change can be shown.
type FileKind string

// The file kinds.
const (
	KindText        FileKind = "text"
	KindBinary      FileKind = "binary"
	KindSubmodule   FileKind = "submodule"
	KindModeOnly    FileKind = "mode"
	KindUnavailable FileKind = "unavailable"
)

// FileScope is which diff of a file is asked for or shown.
type FileScope string

// The file scopes: the snapshot diff, or the interdiff since the previously viewed version.
const (
	ScopeAll   FileScope = "all"
	ScopeSince FileScope = "since"
)

// SinceUnavailable says why a file shows all its changes instead of its interdiff.
type SinceUnavailable string

// The reasons.
const (
	SinceMissing SinceUnavailable = "missing"
	SinceNotText SinceUnavailable = "not_text"
)

// FileSide is one side of a file.
type FileSide struct {
	Present bool  `json:"present"`
	Lines   int   `json:"lines"`
	Size    int64 `json:"size"`
}

// Hunk is a hunk of the diff with the gap before it.
type Hunk struct {
	Header      string  `json:"header"`
	GapBefore   *Gap    `json:"gap_before,omitzero"`
	Blocks      []Block `json:"blocks"`
	ChangedRows int     `json:"changed_rows"`
}

// Gap is a run of unchanged lines not in any hunk: new-side lines From..To, which are old-side
// lines OldFrom onwards.
type Gap struct {
	From    int `json:"from"`
	To      int `json:"to"`
	OldFrom int `json:"old_from"`
}

// Block contains either context or aligned changes. Each side occurs once in source order.
type Block struct {
	Context []Line      `json:"ctx,omitzero"`
	Changes []ChangeRow `json:"changes,omitzero"`
}

// ChangeRow carries a deletion, an addition, or both when the server paired them.
type ChangeRow struct {
	Old *Line `json:"old,omitzero"`
	New *Line `json:"new,omitzero"`
}

// Line is one shown line. Old or New is zero when the line has no number on that side.
type Line struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Old   int              `json:"old,omitzero"`
	New   int              `json:"new,omitzero"`
	Text  string           `json:"t"`
	NoEOL bool             `json:"n,omitzero"`
	Spans Spans            `json:"s,omitzero"`
	Words []worddiff.Range `json:"w,omitzero"`
}

// Spans is a line's highlight spans on the wire: [{"c":class,"t":text}], with c omitted for
// plain text. A conversion from []highlight.Span copies nothing.
type Spans []highlight.Span //nolint:recvcheck // decoding needs a pointer; encoding a value must work too

// MarshalJSONTo writes the spans token by token, with no intermediate values.
func (sp Spans) MarshalJSONTo(enc *jsontext.Encoder) error {
	var err error
	write := func(t jsontext.Token) {
		if err == nil {
			err = enc.WriteToken(t)
		}
	}
	write(jsontext.BeginArray)
	for _, x := range sp {
		write(jsontext.BeginObject)
		if x.Class != highlight.ClassPlain {
			write(jsontext.String("c"))
			write(jsontext.String(string(x.Class)))
		}
		write(jsontext.String("t"))
		write(jsontext.String(x.Text))
		write(jsontext.EndObject)
	}
	write(jsontext.EndArray)
	return err
}

// UnmarshalJSONFrom reads what MarshalJSONTo writes.
func (sp *Spans) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var spans []struct {
		Class highlight.Class `json:"c"`
		Text  string          `json:"t"`
	}
	if err := json.UnmarshalDecode(dec, &spans); err != nil {
		return err
	}
	*sp = make(Spans, len(spans))
	for i, x := range spans {
		(*sp)[i] = highlight.Span{Class: x.Class, Text: x.Text}
	}
	return nil
}

// ContextLines is the reply of GET /api/file/context.
type ContextLines struct {
	Lines       []Line `json:"lines"`
	Highlighted bool   `json:"highlighted"`
}

// Symbols is the reply of GET /api/file/symbols: a file's changed declarations, or why they are not
// known.
type Symbols struct {
	Unavailable string   `json:"unavailable,omitzero"`
	Entries     []Symbol `json:"entries"`
	Omitted     int      `json:"omitted"`
}

// Symbol is one changed declaration. Only one side is set when the other has no declaration to pair it with.
type Symbol struct {
	Old  *SymbolSite `json:"old,omitzero"`
	New  *SymbolSite `json:"new,omitzero"`
	Name string      `json:"name"`
}

// SymbolSite is where a declaration is on one side. Line has its name. First is the first changed
// line of its own, not of a declaration listed inside it, or Line when there is none.
type SymbolSite struct {
	Line  int `json:"line"`
	First int `json:"first"`
}

// Definitions is the reply of GET /api/file/definitions: what the names on a line mean, or why that is not known.
// Problem is what kept the server from loading the whole project, so that places may be missing.
type Definitions struct {
	Unavailable string       `json:"unavailable,omitzero"`
	Problem     string       `json:"problem,omitzero"`
	Names       []Definition `json:"names"`
}

// Definition is what a language server says of one name. About is the declaration and its documentation, as
// plain text. The places are only those in the reviewed files. Implementations has, for a concrete Go type or
// method, the interfaces that it implements. NoImplementations is the server's reason for giving none.
type Definition struct {
	Name              string  `json:"name"`
	About             string  `json:"about"`
	NoImplementations string  `json:"no_implementations,omitzero"`
	Definitions       []Place `json:"definitions"`
	Implementations   []Place `json:"implementations"`
	Omitted           int     `json:"omitted"` // implementations left out of a long list
}

// Place is a line of a file of the snapshot, which need not be a changed one.
type Place struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}
