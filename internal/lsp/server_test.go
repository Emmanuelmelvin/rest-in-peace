package lsp

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/check"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// client drives a Server over in-memory pipes, like an editor would.
type client struct {
	t      *testing.T
	in     *io.PipeWriter // to the server
	conn   *conn          // from the server
	nextID int
	done   chan error

	mu    sync.Mutex
	resps map[int]json.RawMessage
	errs  map[int]*rpcError
	diags map[string][]PublishDiagnosticsParams
	cond  *sync.Cond
}

func newClient(t *testing.T) *client {
	t.Helper()
	srvIn, cliOut := io.Pipe()
	cliIn, srvOut := io.Pipe()
	c := &client{t: t, in: cliOut, conn: newConn(cliIn, io.Discard), done: make(chan error, 1),
		resps: map[int]json.RawMessage{}, errs: map[int]*rpcError{}, diags: map[string][]PublishDiagnosticsParams{}}
	c.cond = sync.NewCond(&c.mu)
	go func() {
		c.done <- Run(srvIn, srvOut, Options{Debounce: 5 * time.Millisecond})
		srvOut.Close()
	}()
	go c.readLoop()
	t.Cleanup(func() { cliOut.Close() })
	c.request("initialize", map[string]any{"capabilities": map[string]any{}})
	c.notify("initialized", map[string]any{})
	return c
}

func (c *client) readLoop() {
	for {
		body, err := c.conn.read()
		if err != nil {
			return
		}
		var m struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *rpcError       `json:"error"`
		}
		if err := json.Unmarshal(body, &m); err != nil {
			continue
		}
		c.mu.Lock()
		switch {
		case m.ID != nil && m.Error != nil:
			c.errs[*m.ID] = m.Error
		case m.ID != nil:
			c.resps[*m.ID] = m.Result
		case m.Method == "textDocument/publishDiagnostics":
			var p PublishDiagnosticsParams
			if json.Unmarshal(m.Params, &p) == nil {
				c.diags[p.URI] = append(c.diags[p.URI], p)
			}
		}
		c.cond.Broadcast()
		c.mu.Unlock()
	}
}

func (c *client) send(v any) {
	body, _ := json.Marshal(v)
	if _, err := io.WriteString(c.in, "Content-Length: "+itoa(len(body))+"\r\n\r\n"+string(body)); err != nil {
		c.t.Fatalf("send: %v", err)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func (c *client) notify(method string, params any) {
	c.send(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

// request sends a request and decodes its result into a fresh value.
func (c *client) request(method string, params any) json.RawMessage {
	c.t.Helper()
	c.nextID++
	id := c.nextID
	c.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	deadline := time.Now().Add(30 * time.Second)
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		if r, ok := c.resps[id]; ok {
			return r
		}
		if e, ok := c.errs[id]; ok {
			c.t.Fatalf("%s: error %d %s", method, e.Code, e.Message)
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("%s: no response", method)
		}
		c.waitLocked()
	}
}

// waitLocked waits for the next message, or 50 ms.
func (c *client) waitLocked() {
	t := time.AfterFunc(50*time.Millisecond, func() { c.mu.Lock(); c.cond.Broadcast(); c.mu.Unlock() })
	c.cond.Wait()
	t.Stop()
}

// diagnostics waits for diagnostics for uri at version.
func (c *client) diagnostics(uri string, version int) []Diagnostic {
	c.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		for _, p := range c.diags[uri] {
			if p.Version != nil && *p.Version == version {
				return p.Diagnostics
			}
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("no diagnostics for %s version %d; got %+v", uri, version, c.diags[uri])
		}
		c.waitLocked()
	}
}

func (c *client) open(path, text string) string {
	uri := pathToURI(path)
	c.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "languageId": "ripbasic", "version": 1, "text": text}})
	return uri
}

func (c *client) change(uri string, version int, text string) {
	c.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": version},
		"contentChanges": []map[string]any{{"text": text}}})
}

func at(uri string, line, char int) map[string]any {
	return map[string]any{"textDocument": map[string]any{"uri": uri}, "position": map[string]any{"line": line, "character": char}}
}

func writeFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// position finds the line and character of the first occurrence of sub in
// text, plus offset characters.
func position(t *testing.T, text, sub string, offset int) (int, int) {
	t.Helper()
	for i, l := range splitLines(text) {
		if j := strings.Index(l, sub); j >= 0 {
			return i, j + offset
		}
	}
	t.Fatalf("%q not in text", sub)
	return 0, 0
}

// ---- tests ----

func TestLifecycle(t *testing.T) {
	c := newClient(t)
	c.request("shutdown", nil)
	c.notify("exit", nil)
	select {
	case err := <-c.done:
		if err != nil {
			t.Fatalf("Run returned %v after a clean shutdown", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not exit")
	}
}

func TestUnknownRequestIsAnError(t *testing.T) {
	c := newClient(t)
	c.nextID++
	c.send(map[string]any{"jsonrpc": "2.0", "id": c.nextID, "method": "textDocument/rename", "params": map[string]any{}})
	deadline := time.Now().Add(10 * time.Second)
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.errs[c.nextID] == nil {
		if time.Now().After(deadline) {
			t.Fatal("no error reply")
		}
		c.waitLocked()
	}
	if c.errs[c.nextID].Code != codeMethodNotFound {
		t.Fatalf("got %+v", c.errs[c.nextID])
	}
}

// TestDiagnosticsMatchCheck covers Requirement 17.7: the editor shows the
// same diagnostics, in the same words, as rip check.
func TestDiagnosticsMatchCheck(t *testing.T) {
	dir := t.TempDir()
	text := "PRINT 1 +\nPRINT ghost\nIF TRUE THEN\n  PRINT 2\n"
	path := writeFile(t, dir, "main.bas", text)

	res, err := compiler.Compile(path, compiler.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, d := range res.Diagnostics {
		want = append(want, d.String())
	}
	if len(want) != 3 {
		t.Fatalf("test program should give 3 diagnostics, got %v", want)
	}

	c := newClient(t)
	uri := c.open(path, text)
	got := c.diagnostics(uri, 1)
	var msgs []string
	for _, d := range got {
		msgs = append(msgs, d.Message)
		if d.Source != "rip" || d.Severity != SeverityError {
			t.Errorf("diagnostic %+v: want source rip, severity error", d)
		}
	}
	if strings.Join(msgs, "\n") != strings.Join(want, "\n") {
		t.Fatalf("editor diagnostics differ from rip check:\n got: %q\nwant: %q", msgs, want)
	}
	if r := got[1].Range; r.Start.Line != 1 || r.Start.Character != 6 || r.End.Character != 11 {
		t.Errorf("undefined-name range = %+v, want line 1, characters 6–11 (ghost)", r)
	}
}

// TestUnsavedChanges checks the editor's text, not the file on disk.
func TestUnsavedChanges(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "main.bas", "PRINT ghost\n")
	c := newClient(t)
	uri := c.open(path, "PRINT ghost\n")
	if ds := c.diagnostics(uri, 1); len(ds) != 1 {
		t.Fatalf("want 1 diagnostic, got %+v", ds)
	}
	c.change(uri, 2, "ghost = 1\nPRINT ghost\n")
	if ds := c.diagnostics(uri, 2); len(ds) != 0 {
		t.Fatalf("the fix isn't saved, but the editor's text has no errors; got %+v", ds)
	}
}

const billing = `EXPORT FUNCTION Tax(amount AS DECIMAL, rate = 0.075) AS DECIMAL
  RETURN ROUND(amount * rate, 2)
END FUNCTION
`

const mainText = `IMPORT { Tax } FROM "./billing.bas"
IMPORT strings FROM GO "strings"
CONST SHOP = "GRAVEYARD"
DIM total AS DECIMAL = DECIMAL("10.00")

ROUTE GET "/tax" CALL GetTax
ROUTE GROUP "/v1"
  ROUTE GET "/ping" CALL Ping
END GROUP
SERVE

FUNCTION GetTax(req)
  DIM rate AS NUMBER = 0.1
  LET due = Tax(total, rate)
  RETURN {"due": due, "shop": strings.ToLower(SHOP), "id": req.params}
END FUNCTION

FUNCTION Ping(req)
  RETURN {"ok": TRUE}
END FUNCTION
`

// program opens main.bas (importing billing.bas and a Go package) and waits
// for its first check, so imported names resolve.
func program(t *testing.T) (*client, string, string) {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "billing.bas", billing)
	path := writeFile(t, dir, "main.bas", mainText)
	c := newClient(t)
	uri := c.open(path, mainText)
	if ds := c.diagnostics(uri, 1); len(ds) != 0 {
		t.Fatalf("test program should be clean, got %+v", ds)
	}
	return c, uri, dir
}

func hoverText(t *testing.T, c *client, uri, sub string, offset int) string {
	t.Helper()
	l, ch := position(t, mainText, sub, offset)
	raw := c.request("textDocument/hover", at(uri, l, ch))
	var h *Hover
	if err := json.Unmarshal(raw, &h); err != nil {
		t.Fatal(err)
	}
	if h == nil {
		return ""
	}
	return h.Contents.Value
}

func TestHover(t *testing.T) {
	c, uri, _ := program(t)
	for _, tc := range []struct{ sub, want string }{
		{"Tax(total", "EXPORT FUNCTION TAX(AMOUNT AS DECIMAL, RATE = …) AS DECIMAL"},
		{"Tax(total", "Declared in `billing.bas:1`"},
		{"CALL GetTax", "handler function"},
		{"GetTax(req)", "FUNCTION GETTAX(REQ)"},
		{"rate)", "DIM RATE AS NUMBER"},
		{"total, rate", "DIM TOTAL AS DECIMAL"},
		{"SHOP)", "CONST SHOP"},
		{"DECIMAL(\"10", "DECIMAL(s) → DECIMAL"},
		{"AS DECIMAL =", "AS DECIMAL"},
		{"ToLower", "func ToLower(s string) string"},
		{"strings.ToLower", `IMPORT strings FROM GO "strings"`},
		{"params}", "Path parameters"},
	} {
		off := 0
		switch tc.sub {
		case "AS DECIMAL =":
			off = 3
		case "params}":
			off = 1
		}
		if got := hoverText(t, c, uri, tc.sub, off); !strings.Contains(got, tc.want) {
			t.Errorf("hover on %q = %q, want it to contain %q", tc.sub, got, tc.want)
		}
	}
	if got := hoverText(t, c, uri, `"/tax"`, 2); got != "" {
		t.Errorf("hover inside a string = %q, want nothing", got)
	}
}

func TestDefinition(t *testing.T) {
	c, uri, dir := program(t)
	def := func(sub string, offset int) *Location {
		l, ch := position(t, mainText, sub, offset)
		var loc *Location
		if err := json.Unmarshal(c.request("textDocument/definition", at(uri, l, ch)), &loc); err != nil {
			t.Fatal(err)
		}
		return loc
	}
	if loc := def("CALL GetTax", 6); loc == nil || loc.URI != uri || loc.Range.Start.Line != 11 || loc.Range.Start.Character != 9 {
		t.Errorf("GetTax → %+v, want main.bas line 11, character 9", loc)
	}
	if loc := def("total, rate", 0); loc == nil || loc.Range.Start.Line != 3 || loc.Range.Start.Character != 4 {
		t.Errorf("total → %+v, want line 3, character 4", loc)
	}
	if loc := def("rate)", 0); loc == nil || loc.Range.Start.Line != 12 {
		t.Errorf("rate → %+v, want the DIM on line 12", loc)
	}
	loc := def("Tax(total", 0)
	if loc == nil || !samePathURI(loc.URI, filepath.Join(dir, "billing.bas")) || loc.Range.Start.Line != 0 || loc.Range.Start.Character != 16 {
		t.Errorf("Tax → %+v, want billing.bas line 0, character 16", loc)
	}
	if loc := def(`DECIMAL("10`, 0); loc != nil {
		t.Errorf("a built-in has no definition, got %+v", loc)
	}
}

func samePathURI(uri, path string) bool {
	p, ok := uriToPath(uri)
	return ok && samePath(p, path)
}

func TestDocumentSymbols(t *testing.T) {
	c, uri, _ := program(t)
	var syms []DocumentSymbol
	if err := json.Unmarshal(c.request("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": uri}}), &syms); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range syms {
		names = append(names, s.Name)
		for _, ch := range s.Children {
			names = append(names, "  "+ch.Name)
		}
	}
	want := []string{"strings", "SHOP", "total", "GET /tax", "ROUTE GROUP /v1", "  GET /v1/ping", "GetTax", "Ping"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("symbols = %q\nwant      %q", names, want)
	}
	for _, s := range syms {
		if s.Name == "GetTax" && (s.Range.Start.Line != 11 || s.Range.End.Line != 15) {
			t.Errorf("GetTax spans %+v, want lines 11–15", s.Range)
		}
	}
}

func labels(t *testing.T, c *client, uri string, line, char int) map[string]CompletionItem {
	t.Helper()
	var list CompletionList
	if err := json.Unmarshal(c.request("textDocument/completion", at(uri, line, char)), &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]CompletionItem{}
	for _, it := range list.Items {
		out[it.Label] = it
	}
	return out
}

func TestCompletion(t *testing.T) {
	c, uri, _ := program(t)

	// Inside GetTax, at the start of a statement: keywords, locals, globals,
	// imported names and built-ins.
	text := strings.Replace(mainText, "  RETURN {", "  \n  RETURN {", 1)
	c.change(uri, 2, text)
	c.diagnostics(uri, 2)
	l, _ := position(t, text, "  RETURN {", 0)
	items := labels(t, c, uri, l-1, 2)
	for _, want := range []string{"IF", "FOR", "rate", "due", "req", "total", "SHOP", "GetTax", "Tax", "strings", "UUID", "LEN", "TRUE"} {
		if _, ok := items[want]; !ok {
			t.Errorf("completion at statement start is missing %q", want)
		}
	}
	if it := items["Tax"]; it.InsertText != "Tax($0)" || it.Documentation == nil || !strings.Contains(it.Documentation.Value, "billing.bas") {
		t.Errorf("Tax item = %+v", it)
	}
	if _, ok := items["GOTO"]; ok {
		t.Error("GOTO is classic-only and this file is structured")
	}

	// After AS: types only.
	l, ch := position(t, text, "AS NUMBER", 3)
	items = labels(t, c, uri, l, ch)
	if _, ok := items["DECIMAL"]; !ok || len(items) != 10 {
		t.Errorf("after AS: %d items, want the 10 types", len(items))
	}

	// After req. and strings.
	l, ch = position(t, text, "req.params", 4)
	if _, ok := labels(t, c, uri, l, ch)["query"]; !ok {
		t.Error("req. should offer query")
	}
	l, ch = position(t, text, "strings.ToLower", 8)
	if it, ok := labels(t, c, uri, l, ch)["ToUpper"]; !ok || it.Detail != "func ToUpper(s string) string" {
		t.Errorf("strings. should offer ToUpper with its signature, got %+v", it)
	}
}

func TestSignatureHelp(t *testing.T) {
	c, uri, _ := program(t)
	sig := func(sub string, offset int) *SignatureHelp {
		l, ch := position(t, mainText, sub, offset)
		var h *SignatureHelp
		if err := json.Unmarshal(c.request("textDocument/signatureHelp", at(uri, l, ch)), &h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	h := sig("Tax(total, rate)", len("Tax(total, "))
	if h == nil || h.Signatures[0].Label != "Tax(AMOUNT AS DECIMAL, RATE)" || h.ActiveParameter != 1 {
		t.Errorf("in Tax(total, |) got %+v", h)
	}
	h = sig(`DECIMAL("10`, len("DECIMAL("))
	if h == nil || h.Signatures[0].Label != "DECIMAL(s) → DECIMAL" || h.ActiveParameter != 0 {
		t.Errorf(`in DECIMAL(|"10.00") got %+v`, h)
	}
	h = sig("ToLower(SHOP)", len("ToLower("))
	if h == nil || h.Signatures[0].Label != "ToLower(s string)" {
		t.Errorf("in strings.ToLower(|) got %+v", h)
	}
	if h := sig("SERVE", 2); h != nil {
		t.Errorf("outside a call got %+v", h)
	}
}

// TestReferenceCoversBuiltins keeps reference.json (shared with the VS Code
// extension) in step with the checker: every built-in has docs.
func TestReferenceCoversBuiltins(t *testing.T) {
	ref, err := loadReference()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range check.BuiltinNames() {
		if ref.builtin[n] == nil {
			t.Errorf("built-in %s has no entry in editors/vscode/src/reference.json", n)
		}
	}
	for _, b := range ref.Builtins {
		if b.Doc == "" {
			t.Errorf("built-in %s has no doc", b.Name)
		}
	}
}

func TestPositions(t *testing.T) {
	lines := splitLines("PRINT \"é😀\" + x\r\nnext")
	// x is rune column 13 (1-based); 😀 is two UTF-16 units.
	p := toPosition(lines, tokenPos(2, 1))
	if p != (Position{Line: 1}) {
		t.Errorf("line 2 col 1 → %+v", p)
	}
	if p := toPosition(lines, tokenPos(1, 13)); p.Character != 13 {
		t.Errorf("x → character %d, want 13", p.Character)
	}
	if back := fromPosition(lines, "f", Position{Line: 0, Character: 13}); back.Col != 13 {
		t.Errorf("character 13 → col %d, want 13", back.Col)
	}
	for _, path := range []string{filepath.Join(t.TempDir(), "a b", "main.bas")} {
		got, ok := uriToPath(pathToURI(path))
		if !ok || !samePath(got, path) {
			t.Errorf("round trip %q → %q → %q", path, pathToURI(path), got)
		}
	}
}

func tokenPos(line, col int) token.Pos { return token.Pos{Line: line, Col: col} }
