package lsp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jacoelho/rvw/internal/language"
)

// Document is a file with the text that a question is about, which the disk may not have.
type Document struct {
	Path string // from the worktree's root, with slashes
	Text []byte
}

// Place is a line of a file, from 1.
type Place struct {
	Path string // from the worktree's root, with slashes; empty for a file outside it
	Line int
}

// Name is what a server says of one name. Any part of it may be missing.
type Name struct {
	About           string // the declaration and its documentation, as plain text
	Refusal         string // why the server gave no implementations, in its own words
	Definitions     []Place
	Implementations []Place // for a concrete Go type or method, the interfaces that it implements
}

// Reads reports whether the server reads a file with that path.
func (s Server) Reads(path string) bool {
	other, ok := reader(path)
	return ok && other.name == s.name
}

// reader returns the server that reads a file with that path. A project with allowJs has JavaScript files too.
func reader(path string) (Server, bool) {
	id := language.Of(path)
	if id == language.JavaScript {
		return typeScript("javascript", ".js"), true
	}
	return For(id)
}

// Names says what the names at some byte offsets of a file mean. The server reads the project from the
// worktree, except for the documents and the file itself, whose text is given. Every path must be one that
// the server reads. The problem is what kept the server from loading the whole project, so that places may be
// missing.
func (s Server) Names(ctx context.Context, worktree string, documents []Document, file Document, offsets []int) (names []Name, problem string, err error) {
	if !utf8.Valid(file.Text) {
		return nil, "", fmt.Errorf("%s is not valid UTF-8", file.Path)
	}
	opened := append(slices.Clone(documents), file)
	err = s.ask(ctx, namesTimeout, func(c *conn, _ string) (err error) {
		names, problem, err = s.names(c, worktree, opened, file, offsets)
		return err
	})
	return names, problem, err
}

func (s Server) names(c *conn, worktree string, opened []Document, file Document, offsets []int) (names []Name, problem string, err error) {
	units, err := s.initialize(c, fileURI(s.projectOf(worktree, file.Path)), object{
		textDocument: object{
			"hover":          object{"contentFormat": []string{"plaintext"}},
			"definition":     object{},
			"implementation": object{},
		},
		"experimental": object{"serverStatusNotification": true},
	})
	if err != nil {
		return nil, "", err
	}
	opening := make([]object, len(opened))
	for i, d := range opened {
		server, _ := reader(d.Path)
		opening[i] = server.opened(fileURI(filepath.Join(worktree, d.Path)), bytes.ToValidUTF8(d.Text, []byte(string(utf8.RuneError))))
	}
	if err = c.send(opening...); err != nil {
		return nil, "", err
	}
	if s.reportsLoading {
		if problem, err = c.loaded(); err != nil {
			return nil, "", err
		}
	}
	text, known, why := s.text(file.Text, units), false, problem
	names = make([]Name, len(offsets))
	for i, at := range offsets {
		target := object{
			textDocument: identifier(fileURI(filepath.Join(worktree, file.Path))),
			"position":   text.position(at, units),
		}
		var refusal string
		if names[i], refusal, err = c.name(worktree, target); err != nil {
			return nil, "", err
		}
		why = cmp.Or(why, refusal)
		known = known || names[i].About != "" || len(names[i].Definitions) > 0
	}
	if !known && why != "" {
		return nil, "", errors.New(why)
	}
	return names, problem, nil
}

// projectOf returns the nearest directory at or above a file that has the server's project file, or the worktree.
func (s Server) projectOf(worktree, path string) string {
	for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(worktree, dir, s.project)); err == nil {
			return filepath.Join(worktree, dir)
		}
	}
	return worktree
}

// loaded waits until the server has loaded the project, and returns the first line of its problem with it.
func (c *conn) loaded() (problem string, err error) {
	for {
		m, err := c.next()
		if err != nil {
			return "", err
		}
		if m.Method != "experimental/serverStatus" {
			continue
		}
		var status struct {
			Health    string `json:"health"`
			Message   string `json:"message"`
			Quiescent bool   `json:"quiescent"`
		}
		if err := json.Unmarshal(m.Params, &status); err != nil {
			return "", err
		}
		if status.Quiescent {
			if status.Health != "ok" {
				problem, _, _ = strings.Cut(status.Message, "\n")
			}
			return problem, nil
		}
	}
}

type location struct {
	URI   string `json:"uri"`
	Range span   `json:"range"`
}

// name asks about one name. A server refuses a question that does not fit the name, such as the
// implementations of a variable, and that leaves the other answers. The refusal is of the text or the definition.
func (c *conn) name(worktree string, target object) (out Name, refusal string, err error) {
	var hover struct {
		Contents struct {
			Value string `json:"value"`
		} `json:"contents"`
	}
	refusal, err = c.allowed("textDocument/hover", target, &hover)
	if err != nil {
		return Name{}, "", err
	}
	out.About = strings.TrimSpace(hover.Contents.Value)
	var undefined string
	if out.Definitions, undefined, err = c.places("textDocument/definition", worktree, target); err != nil {
		return Name{}, "", err
	}
	out.Implementations, out.Refusal, err = c.places("textDocument/implementation", worktree, target)
	return out, cmp.Or(refusal, undefined), err
}

// allowed is request, but returns the server's refusal apart from the errors that end the conversation.
func (c *conn) allowed(method string, params object, result any) (refusal string, err error) {
	err = c.request(method, params, result)
	if refused, ok := errors.AsType[replyError](err); ok {
		return strings.TrimPrefix(string(refused), method+": "), nil
	}
	return "", err
}

func (c *conn) places(method, worktree string, target object) (places []Place, refusal string, err error) {
	var reply jsontext.Value
	if refusal, err = c.allowed(method, target, &reply); err != nil || refusal != "" {
		return nil, refusal, err
	}
	var found []location
	if bytes.HasPrefix(reply, []byte("{")) {
		found = make([]location, 1)
		err = json.Unmarshal(reply, &found[0])
	} else {
		err = json.Unmarshal(reply, &found)
	}
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", method, err)
	}
	for _, l := range found {
		places = append(places, Place{Path: within(worktree, l.URI), Line: l.Range.Start.Line + 1})
	}
	return places, "", nil
}

// within returns the path of a file from the worktree's root, or nothing for one outside it.
func within(worktree, uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	path, err := filepath.Rel(worktree, u.Path)
	if err != nil || !filepath.IsLocal(path) {
		return ""
	}
	return filepath.ToSlash(path)
}
