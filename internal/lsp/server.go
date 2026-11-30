package lsp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/diag"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/lexer"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/parser"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// Options configure a Server.
type Options struct {
	// Debounce is how long the server waits after the last edit before it
	// re-checks a file. Zero means 250 ms.
	Debounce time.Duration
	// Log receives the server's own errors. Nil means stderr.
	Log *log.Logger
	// Version is reported to the client.
	Version string
}

// Server is one language-server session.
type Server struct {
	conn     *conn
	ref      *reference
	log      *log.Logger
	debounce time.Duration
	version  string

	mu       sync.Mutex
	docs     map[string]*document // by URI
	timers   map[string]*time.Timer
	shutdown bool
}

// document is a file open in the editor.
type document struct {
	uri, path string
	version   int
	text      string
	lines     []string
	toks      []token.Token
	mode      token.Mode
	index     *fileIndex
	analysis  *compiler.Analysis // the last finished check; nil until one is done
	others    map[string]*fileIndex
}

// Run serves one session on in and out until the client sends exit or
// closes the stream. It returns nil after a clean shutdown.
func Run(in io.Reader, out io.Writer, opts Options) error {
	ref, err := loadReference()
	if err != nil {
		return err
	}
	s := &Server{
		conn:     newConn(in, out),
		ref:      ref,
		log:      opts.Log,
		debounce: opts.Debounce,
		version:  opts.Version,
		docs:     map[string]*document{},
		timers:   map[string]*time.Timer{},
	}
	if s.log == nil {
		s.log = log.New(io.Discard, "", 0)
	}
	if s.debounce == 0 {
		s.debounce = 250 * time.Millisecond
	}
	defer s.stopTimers()
	for {
		body, err := s.conn.read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var req request
		if err := json.Unmarshal(body, &req); err != nil {
			s.log.Printf("bad message: %v", err)
			continue
		}
		if req.Method == "exit" {
			s.mu.Lock()
			clean := s.shutdown
			s.mu.Unlock()
			if !clean {
				return errors.New("exit before shutdown")
			}
			return nil
		}
		s.handle(&req)
	}
}

// handle runs one request or notification. A panic is logged and, for a
// request, answered with an internal error, so one bad request can't take
// the server down.
func (s *Server) handle(req *request) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Printf("panic in %s: %v\n%s", req.Method, r, debug.Stack())
			if req.ID != nil {
				s.replyError(req.ID, codeInternalError, fmt.Sprintf("internal error in %s", req.Method))
			}
		}
	}()
	result, err := s.dispatch(req)
	if req.ID == nil {
		return // notifications get no reply
	}
	var re *rpcError
	if errors.As(err, &re) {
		s.replyError(req.ID, re.Code, re.Message)
		return
	}
	if err != nil {
		s.replyError(req.ID, codeInternalError, err.Error())
		return
	}
	if werr := s.conn.write(response{JSONRPC: "2.0", ID: req.ID, Result: result}); werr != nil {
		s.log.Printf("write: %v", werr)
	}
}

func (e *rpcError) Error() string { return e.Message }

func (s *Server) replyError(id *json.RawMessage, code int, msg string) {
	if err := s.conn.write(errorResponse{JSONRPC: "2.0", ID: id, Error: rpcError{Code: code, Message: msg}}); err != nil {
		s.log.Printf("write: %v", err)
	}
}

func decode[T any](req *request) (*T, error) {
	var v T
	if err := json.Unmarshal(req.Params, &v); err != nil {
		return nil, &rpcError{Code: codeInvalidParams, Message: err.Error()}
	}
	return &v, nil
}

func (s *Server) dispatch(req *request) (any, error) {
	switch req.Method {
	case "initialize":
		return InitializeResult{
			Capabilities: ServerCapabilities{
				TextDocumentSync:       TextDocumentSyncOptions{OpenClose: true, Change: 1, Save: SaveOptions{}},
				HoverProvider:          true,
				DefinitionProvider:     true,
				DocumentSymbolProvider: true,
				CompletionProvider:     CompletionOptions{TriggerCharacters: []string{"."}},
				SignatureHelpProvider:  SignatureHelpOptions{TriggerCharacters: []string{"(", ","}},
			},
			ServerInfo: ServerInfo{Name: "rip lsp", Version: s.version},
		}, nil
	case "initialized", "$/cancelRequest", "$/setTrace", "workspace/didChangeConfiguration", "workspace/didChangeWatchedFiles":
		return nil, nil
	case "shutdown":
		s.mu.Lock()
		s.shutdown = true
		s.mu.Unlock()
		return nil, nil

	case "textDocument/didOpen":
		p, err := decode[DidOpenParams](req)
		if err != nil {
			return nil, err
		}
		s.setText(p.TextDocument.URI, p.TextDocument.Version, p.TextDocument.Text)
		return nil, nil
	case "textDocument/didChange":
		p, err := decode[DidChangeParams](req)
		if err != nil {
			return nil, err
		}
		if n := len(p.ContentChanges); n > 0 {
			s.setText(p.TextDocument.URI, p.TextDocument.Version, p.ContentChanges[n-1].Text)
		}
		return nil, nil
	case "textDocument/didSave":
		// A saved file can change what the files importing it see, so every
		// open file is checked again.
		s.mu.Lock()
		for uri := range s.docs {
			s.schedule(uri, 0)
		}
		s.mu.Unlock()
		return nil, nil
	case "textDocument/didClose":
		p, err := decode[DidCloseParams](req)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		delete(s.docs, p.TextDocument.URI)
		if t := s.timers[p.TextDocument.URI]; t != nil {
			t.Stop()
			delete(s.timers, p.TextDocument.URI)
		}
		s.mu.Unlock()
		s.publish(p.TextDocument.URI, nil, []Diagnostic{})
		return nil, nil

	case "textDocument/hover":
		p, err := decode[TextDocumentPositionParams](req)
		if err != nil {
			return nil, err
		}
		return s.withDoc(p.TextDocument.URI, func(d *document) any { return s.hover(d, p.Position) }), nil
	case "textDocument/definition":
		p, err := decode[TextDocumentPositionParams](req)
		if err != nil {
			return nil, err
		}
		return s.withDoc(p.TextDocument.URI, func(d *document) any { return s.definition(d, p.Position) }), nil
	case "textDocument/documentSymbol":
		p, err := decode[struct {
			TextDocument TextDocumentIdentifier `json:"textDocument"`
		}](req)
		if err != nil {
			return nil, err
		}
		return s.withDoc(p.TextDocument.URI, func(d *document) any { return s.symbols(d) }), nil
	case "textDocument/completion":
		p, err := decode[TextDocumentPositionParams](req)
		if err != nil {
			return nil, err
		}
		return s.withDoc(p.TextDocument.URI, func(d *document) any { return s.completion(d, p.Position) }), nil
	case "textDocument/signatureHelp":
		p, err := decode[TextDocumentPositionParams](req)
		if err != nil {
			return nil, err
		}
		return s.withDoc(p.TextDocument.URI, func(d *document) any { return s.signatureHelp(d, p.Position) }), nil
	}
	if req.ID != nil {
		return nil, &rpcError{Code: codeMethodNotFound, Message: "method not supported: " + req.Method}
	}
	return nil, nil
}

// withDoc runs f on the open document uri, or returns nil if it isn't open.
// A typed nil from f (such as a nil *Hover) is returned as JSON null.
func (s *Server) withDoc(uri string, f func(*document) any) any {
	s.mu.Lock()
	d := s.docs[uri]
	s.mu.Unlock()
	if d == nil {
		return nil
	}
	v := f(d)
	switch v := v.(type) {
	case *Hover:
		if v == nil {
			return nil
		}
	case *Location:
		if v == nil {
			return nil
		}
	case *SignatureHelp:
		if v == nil {
			return nil
		}
	}
	return v
}

// setText records a document's new text, re-indexes it at once (so hover and
// completion see the edit) and schedules a full check.
func (s *Server) setText(uri string, version int, text string) {
	d := &document{uri: uri, version: version, text: text, lines: splitLines(text)}
	d.path, _ = uriToPath(uri)
	name := "untitled.bas"
	if d.path != "" {
		name = filepath.Base(d.path)
	}
	d.toks, d.mode, _ = lexer.Lex(name, []byte(text))
	f, _ := parser.Parse(name, d.toks, d.mode)
	d.index = buildIndex(f, d.toks)
	d.index.path, d.index.lines = d.path, d.lines

	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.docs[uri]; old != nil {
		d.analysis, d.others = old.analysis, old.others // until the new check is done
	}
	s.docs[uri] = d
	s.schedule(uri, s.debounce)
}

// schedule checks uri after delay, replacing any check already waiting.
// The caller holds s.mu.
func (s *Server) schedule(uri string, delay time.Duration) {
	if t := s.timers[uri]; t != nil {
		t.Stop()
	}
	s.timers[uri] = time.AfterFunc(delay, func() { s.check(uri) })
}

func (s *Server) stopTimers() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.timers {
		t.Stop()
	}
}

// check runs the compiler on an open document, with every open document's
// unsaved text, and publishes the diagnostics that belong to it.
func (s *Server) check(uri string) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Printf("panic checking %s: %v\n%s", uri, r, debug.Stack())
		}
	}()
	s.mu.Lock()
	d := s.docs[uri]
	overlay := map[string][]byte{}
	for _, od := range s.docs {
		if od.path != "" {
			overlay[od.path] = []byte(od.text)
		}
	}
	s.mu.Unlock()
	if d == nil || d.path == "" {
		return // closed, or an untitled buffer the compiler can't resolve imports for
	}

	a, err := compiler.Analyze(d.path, compiler.Options{}, overlay)
	if err != nil {
		s.log.Printf("check %s: %v", d.path, err)
		return
	}
	others := indexOthers(a, d.path, overlay)

	s.mu.Lock()
	cur := s.docs[uri]
	if cur == nil || cur.version != d.version {
		s.mu.Unlock()
		return // closed or edited meanwhile; a newer check is coming
	}
	cur.analysis, cur.others = a, others
	s.mu.Unlock()

	s.publish(uri, &d.version, toDiagnostics(d, a))
}

// indexOthers indexes the program's files other than the entry, for
// go-to-definition and hover on imported names.
func indexOthers(a *compiler.Analysis, entry string, overlay map[string][]byte) map[string]*fileIndex {
	out := map[string]*fileIndex{}
	for _, f := range a.Program.Files {
		abs := a.Paths[f.Name]
		if abs == "" || samePath(abs, entry) {
			continue
		}
		src := source(abs, overlay)
		toks, _, _ := lexer.Lex(f.Name, src)
		ix := buildIndex(f, toks)
		ix.path, ix.lines = abs, splitLines(string(src))
		out[abs] = ix
	}
	return out
}

// source returns a program file's text: the editor's copy if it is open, or
// the file on disk. The analysis keeps the tree, not the text.
func source(abs string, overlay map[string][]byte) []byte {
	src, ok := overlay[abs]
	if !ok {
		for p, b := range overlay {
			if samePath(p, abs) {
				src, ok = b, true
				break
			}
		}
	}
	if !ok {
		var err error
		if src, err = readFile(abs); err != nil {
			return nil
		}
	}
	return src
}

// toDiagnostics converts the analysis' diagnostics that are in d's file.
// They're the same diagnostics, in the same words, as rip check prints for
// that file (all of them; the editor doesn't need the 20-line cap).
func toDiagnostics(d *document, a *compiler.Analysis) []Diagnostic {
	out := []Diagnostic{}
	for _, dg := range a.Diagnostics {
		abs := a.Paths[dg.Pos.File]
		if abs == "" || !samePath(abs, d.path) {
			continue
		}
		out = append(out, Diagnostic{
			Range:    diagRange(d, dg),
			Severity: severity(dg),
			Source:   "rip",
			Code:     string(dg.Kind),
			Message:  dg.String(),
		})
	}
	return out
}

func severity(d diag.Diagnostic) int {
	if d.Severity == diag.Warning {
		return SeverityWarning
	}
	return SeverityError
}

// diagRange is the token a diagnostic points at, or its whole line.
func diagRange(d *document, dg diag.Diagnostic) Range {
	for _, t := range d.toks {
		if t.Pos.Line == dg.Pos.Line && t.Pos.Col == dg.Pos.Col && t.Kind != token.Newline && t.Kind != token.EOF {
			return tokenRange(d.lines, t)
		}
	}
	return lineRange(d.lines, dg.Pos.Line-1)
}

func (s *Server) publish(uri string, version *int, ds []Diagnostic) {
	err := s.conn.write(notification{JSONRPC: "2.0", Method: "textDocument/publishDiagnostics",
		Params: PublishDiagnosticsParams{URI: uri, Version: version, Diagnostics: ds}})
	if err != nil {
		s.log.Printf("write: %v", err)
	}
}
