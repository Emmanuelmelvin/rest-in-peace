package lsp

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// t117editorNames are the 24 realtime built-ins of design §4.13.
var t117editorNames = []string{
	"SSESTART", "SSESEND", "SSEHOLD", "CONNECTED",
	"SUBSCRIBE", "UNSUBSCRIBE", "PUBLISH",
	"SSEEVENTS", "STREAMREQUEST",
	"STREAMSTART", "STREAMWRITE", "STREAMLINE",
	"FETCHOPEN", "FETCHNEXT", "FETCHCLOSE",
	"WSACCEPT", "WSRECEIVE", "WSSEND", "WSCLOSE", "WSID",
	"WSCONNECT", "WSCLIENTSEND", "WSCLIENTRECEIVE", "WSCLIENTCLOSE",
}

// t117editorText has an SSE handler and an empty statement line to complete on.
const t117editorText = `ROUTE GET "/events" CALL Events
SERVE

FUNCTION Events(req)
  SUBSCRIBE("orders")
  SSESEND("hello", "greeting")
  PUBLISH("orders", {"id": 1})
  
  SSEHOLD()
END FUNCTION
`

func TestT117editorReferenceDocs(t *testing.T) {
	if len(t117editorNames) != 24 {
		t.Fatalf("expected 24 names, have %d", len(t117editorNames))
	}
	ref, err := loadReference()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range t117editorNames {
		b := ref.builtin[n]
		if b == nil {
			t.Errorf("%s has no reference entry", n)
			continue
		}
		if b.Returns == "" {
			t.Errorf("%s has no return type", n)
		}
		if !strings.Contains(b.Doc, "```basic") {
			t.Errorf("%s doc has no example", n)
		}
		testOnly := strings.HasPrefix(n, "WSCLIENT") || n == "WSCONNECT" || n == "SSEEVENTS" || n == "STREAMREQUEST"
		if b.Mode == "classic" {
			t.Errorf("%s must not be a classic-mode built-in", n)
		}
		if testOnly != strings.Contains(b.Doc, "Only under `rip test`") {
			t.Errorf("%s: doc should say %q exactly for the rip test built-ins", n, "Only under `rip test`")
		}
		if !testOnly && !strings.Contains(b.Doc, "Structured mode only") {
			t.Errorf("%s doc should say it is structured mode only", n)
		}
	}
}

func TestT117editorHover(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "main.bas", t117editorText)
	c := newClient(t)
	uri := c.open(path, t117editorText)
	c.diagnostics(uri, 1)
	// PUBLISH works anywhere, so only the handler-only built-ins carry the note.
	for _, tc := range []struct {
		sub, sig    string
		handlerOnly bool
	}{
		{"SSESEND(", "SSESEND(data, [event], [id]) → NIL", true},
		{"PUBLISH(", "PUBLISH(topic, value, [event]) → INTEGER", false},
		{"SSEHOLD(", "SSEHOLD() → NIL", true},
	} {
		l, ch := position(t, t117editorText, tc.sub, 2)
		var h *Hover
		if err := json.Unmarshal(c.request("textDocument/hover", at(uri, l, ch)), &h); err != nil {
			t.Fatal(err)
		}
		if h == nil {
			t.Errorf("no hover on %s", tc.sub)
			continue
		}
		v := h.Contents.Value
		if !strings.Contains(v, tc.sig) {
			t.Errorf("hover on %s = %q, want signature %q", tc.sub, v, tc.sig)
		}
		if strings.Contains(v, "ROUTE handler") != tc.handlerOnly {
			t.Errorf("hover on %s = %q: handler note present = %v, want %v", tc.sub, v, !tc.handlerOnly, tc.handlerOnly)
		}
	}
}

func TestT117editorCompletion(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "main.bas", t117editorText)
	c := newClient(t)
	uri := c.open(path, t117editorText)
	c.diagnostics(uri, 1)
	l, _ := position(t, t117editorText, "SSEHOLD()", 0)
	items := labels(t, c, uri, l-1, 2) // the blank line above SSEHOLD()
	for _, n := range t117editorNames {
		it, ok := items[n]
		if !ok {
			t.Errorf("completion is missing %s", n)
			continue
		}
		if it.Documentation == nil || !strings.Contains(it.Documentation.Value, "```basic") {
			t.Errorf("completion for %s has no example in its docs", n)
		}
	}
}

func TestT117editorSignatureHelp(t *testing.T) {
	dir := t.TempDir()
	text := "FUNCTION F(req)\n  PUBLISH(\"a\", 1)\nEND FUNCTION\n"
	path := writeFile(t, dir, "main.bas", text)
	c := newClient(t)
	uri := c.open(path, text)
	c.diagnostics(uri, 1)
	l, ch := position(t, text, "PUBLISH(", len("PUBLISH("))
	var h *SignatureHelp
	if err := json.Unmarshal(c.request("textDocument/signatureHelp", at(uri, l, ch)), &h); err != nil {
		t.Fatal(err)
	}
	if h == nil || len(h.Signatures) == 0 || !strings.HasPrefix(h.Signatures[0].Label, "PUBLISH(topic, value, [event])") {
		t.Errorf("signature help in PUBLISH(| = %+v", h)
	}
}

type t117editorSnippet struct {
	Prefix string   `json:"prefix"`
	Body   []string `json:"body"`
}

func TestT117editorSnippets(t *testing.T) {
	raw, err := os.ReadFile("../../editors/vscode/snippets/realtime.json")
	if err != nil {
		t.Fatal(err)
	}
	var snips map[string]t117editorSnippet
	if err := json.Unmarshal(raw, &snips); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"sseroute":     {"SSESTART", "SUBSCRIBE", "SSEHOLD"},
		"streamexport": {"STREAMSTART", "STREAMLINE"},
		"wsloop":       {"WSACCEPT", "WSRECEIVE", "WSSEND"},
	}
	known := map[string]bool{}
	for _, n := range t117editorNames {
		known[n] = true
	}
	call := regexp.MustCompile(`\b([A-Z]{3,})\(`)
	got := map[string]bool{}
	for name, s := range snips {
		got[s.Prefix] = true
		body := strings.Join(s.Body, "\n")
		for _, w := range want[s.Prefix] {
			if !strings.Contains(body, w+"(") {
				t.Errorf("snippet %q should call %s", name, w)
			}
		}
		for _, m := range call.FindAllStringSubmatch(body, -1) {
			if strings.HasPrefix(m[1], "SSE") || strings.HasPrefix(m[1], "WS") || strings.HasPrefix(m[1], "STREAM") {
				if !known[m[1]] {
					t.Errorf("snippet %q calls %s, which is not a built-in", name, m[1])
				}
			}
		}
	}
	for p := range want {
		if !got[p] {
			t.Errorf("no snippet with prefix %q", p)
		}
	}

	pkgRaw, err := os.ReadFile("../../editors/vscode/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Contributes struct {
			Snippets []struct {
				Language string `json:"language"`
				Path     string `json:"path"`
			} `json:"snippets"`
		} `json:"contributes"`
	}
	if err := json.Unmarshal(pkgRaw, &pkg); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range pkg.Contributes.Snippets {
		if s.Language == "ripbasic" && s.Path == "./snippets/realtime.json" {
			found = true
		}
	}
	if !found {
		t.Error("package.json does not contribute snippets/realtime.json for ripbasic")
	}
}
