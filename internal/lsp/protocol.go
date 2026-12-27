package lsp

import (
	"bufio"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"net/url"
	"os"
	"slices"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// maxMessage bounds one message from the server.
const maxMessage = 32 << 20

// maxOutput bounds all that the server writes.
const maxOutput = 4 * maxMessage

// maxPositions is how many places one request asks about.
const maxPositions = 1000

// errNotServer means that the program ended or wrote something else than the protocol before it
// answered the first request.
var errNotServer = errors.New("not a language server")

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type span struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

// symbol is the protocol's DocumentSymbol.
type symbol struct {
	// around is the source around the name of a variable, whose Range leaves out its statement.
	around    *selection
	Name      string   `json:"name"`
	Children  []symbol `json:"children"`
	Range     span     `json:"range"`
	Selection span     `json:"selectionRange"`
	Kind      int      `json:"kind"`
}

// selection is the protocol's SelectionRange.
type selection struct {
	Parent *selection `json:"parent"`
	Range  span       `json:"range"`
}

// The position encodings that rvw offers. A server that names none uses UTF-16, the protocol's default.
const (
	encodingUTF8  = "utf-8"
	encodingUTF16 = "utf-16"
)

// answer is what a server says of one file.
type answer struct {
	units   func(rune) int // how far a character moves the server's positions
	symbols []symbol
}

type object = map[string]any

type conn struct {
	in  io.Writer
	out *bufio.Reader
	id  int
}

func newConn(in io.Writer, out io.Reader) *conn {
	return &conn{in: in, out: bufio.NewReader(io.LimitReader(out, maxOutput))}
}

func (c *conn) send(message object) error {
	message["jsonrpc"] = "2.0"
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.in, "Content-Length: %d\r\n\r\n%s", len(body), body)
	return err
}

// notify sends a message that has no reply.
func (c *conn) notify(method string, params object) error {
	return c.send(object{"method": method, "params": params})
}

// textDocument is the protocol's name for the file.
const textDocument = "textDocument"

type message struct {
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	Method string         `json:"method"`
	ID     jsontext.Value `json:"id"`
	Result jsontext.Value `json:"result"`
}

func (c *conn) receive() (message, error) {
	header, err := textproto.NewReader(c.out).ReadMIMEHeader()
	if err != nil {
		return message{}, fmt.Errorf("read a message header: %w", err)
	}
	n, err := strconv.Atoi(header.Get("Content-Length"))
	if err != nil || n < 0 || n > maxMessage {
		return message{}, fmt.Errorf("message length %q is not between 0 and %d", header.Get("Content-Length"), maxMessage)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(c.out, body); err != nil {
		return message{}, fmt.Errorf("read a message: %w", err)
	}
	var m message
	if err := json.Unmarshal(body, &m); err != nil {
		return message{}, fmt.Errorf("decode a message: %w", err)
	}
	return m, nil
}

// request sends a request and decodes its result. A server may wait for replies to requests of its
// own, so each gets an empty one.
func (c *conn) request(method string, params object, result any) error {
	c.id++
	if err := c.send(object{"id": c.id, "method": method, "params": params}); err != nil {
		return err
	}
	for {
		m, err := c.receive()
		switch {
		case err != nil:
			return err
		case m.Method != "" && m.ID != nil:
			if err := c.send(object{"id": m.ID, "result": nil}); err != nil {
				return err
			}
		case m.Method != "" || string(m.ID) != strconv.Itoa(c.id):
		case m.Error != nil:
			return replyError(method + ": " + m.Error.Message)
		default:
			return json.Unmarshal(m.Result, result)
		}
	}
}

// replyError is an error that the server itself reported.
type replyError string

func (e replyError) Error() string { return string(e) }

func (s Server) documentSymbols(c *conn, dir string, data []byte) (answer, error) {
	var server struct {
		Capabilities struct {
			PositionEncoding string `json:"positionEncoding"`
		} `json:"capabilities"`
	}
	params := object{
		"processId": os.Getpid(),
		"rootUri":   nil,
		"capabilities": object{
			"general":    object{"positionEncodings": []string{encodingUTF8, encodingUTF16}},
			textDocument: object{"documentSymbol": object{"hierarchicalDocumentSymbolSupport": true}},
		},
	}
	if s.initializationOptions != nil {
		params["initializationOptions"] = s.initializationOptions
	}
	err := c.request("initialize", params, &server)
	if _, replied := errors.AsType[replyError](err); replied {
		return answer{}, err
	}
	if err != nil {
		return answer{}, fmt.Errorf("%w (%w)", errNotServer, err)
	}
	var found answer
	switch encoding := cmp.Or(server.Capabilities.PositionEncoding, encodingUTF16); encoding {
	case encodingUTF8:
		found.units = utf8.RuneLen
	case encodingUTF16:
		found.units = utf16.RuneLen
	default:
		return answer{}, fmt.Errorf("it counts positions in %q, which rvw did not offer", encoding)
	}
	if err = c.notify("initialized", object{}); err != nil {
		return answer{}, err
	}
	uri := (&url.URL{Scheme: "file", Path: dir + "/source" + s.extension}).String()
	err = c.notify("textDocument/didOpen", object{textDocument: object{
		"uri": uri, "languageId": s.languageID, "version": 1, "text": string(data),
	}})
	if err != nil {
		return answer{}, err
	}
	document := object{"uri": uri}
	if err = c.request("textDocument/documentSymbol", object{textDocument: document}, &found.symbols); err != nil {
		return answer{}, err
	}
	if s.bareVariables {
		err = c.surround(document, found.symbols)
	}
	return found, err
}

// surround sets what is around each listed variable.
func (c *conn) surround(document object, found []symbol) error {
	for some := range slices.Chunk(variables(found), maxPositions) {
		at := make([]position, len(some))
		for i, v := range some {
			at[i] = v.Selection.Start
		}
		var around []*selection
		if err := c.request("textDocument/selectionRange", object{textDocument: document, "positions": at}, &around); err != nil {
			return err
		}
		if len(around) != len(some) {
			return fmt.Errorf("it gave %d selection ranges for %d positions", len(around), len(some))
		}
		for i, v := range some {
			v.around = around[i]
		}
	}
	return nil
}

func variables(found []symbol) []*symbol {
	var out []*symbol
	for i := range found {
		s := &found[i]
		if s.Kind == kindVariable {
			out = append(out, s)
		}
		if hasMembers(s.Kind) {
			out = append(out, variables(s.Children)...)
		}
	}
	return out
}
