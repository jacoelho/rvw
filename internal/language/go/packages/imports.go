package packages

import (
	"bytes"
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"strconv"
)

// firstRead holds the import declarations of nearly every Go file.
const firstRead = 8 << 10

// importPaths returns the import paths that a Go file declares. It reads little further than the declarations,
// and takes what it can from a file with syntax errors.
func importPaths(src io.Reader) ([]string, error) {
	var buf bytes.Buffer
	for want := int64(firstRead); ; want = int64(buf.Len()) {
		n, err := io.CopyN(&buf, src, want)
		whole := errors.Is(err, io.EOF)
		if err != nil && !whole {
			return nil, err
		}
		if paths, ended := scanImports(buf.Bytes()); ended || whole || n == 0 {
			return paths, nil
		}
		if buf.Len() >= maxRead {
			return nil, fmt.Errorf("the imports do not end within the first %d MiB", maxRead>>20)
		}
	}
}

// scanImports returns the import paths in the head of a file, and whether a declaration of another kind
// follows them. A token that touches the end of head may be cut, so it decides nothing.
func scanImports(head []byte) (paths []string, ended bool) {
	var s scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(head))
	s.Init(file, head, nil, 0)
	for {
		pos, tok, lit := s.Scan()
		switch tok {
		case token.STRING:
			if p, err := strconv.Unquote(lit); err == nil {
				paths = append(paths, p)
			}
		case token.PACKAGE, token.IMPORT, token.IDENT, token.PERIOD, token.SEMICOLON, token.LPAREN, token.RPAREN:
		case token.EOF:
			return paths, false
		default:
			return paths, file.Offset(pos)+max(len(lit), len(tok.String())) < len(head)
		}
	}
}
