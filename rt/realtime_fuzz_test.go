package rt

import (
	"bufio"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// Fuzz targets for the realtime wire formats (task 11.6, Requirements 17.4
// and 18.1). Run them with, for example:
//
//	go test ./rt -run '^$' -fuzz '^FuzzSSEEncode$' -fuzztime 30s
//
// Under plain `go test` they replay the seeds and any crasher committed under
// rt/testdata/fuzz/. FuzzSSEEncode and FuzzNDJSONLine drive the real built-ins
// (SSESEND, STREAMLINE) through an in-process route, so they need tracks A (9.1)
// and G (10.1) merged; until then the stubs panic "not built yet" and the
// targets skip.

// t116fuzzServe runs h as GET /s on a fresh App and returns the response body.
// It reports what the handler panicked with, if anything, instead of
// re-panicking.
func t116fuzzServe(h func(c *Ctx)) (body string, panicked any) {
	a := NewApp("main.bas")
	a.Route("GET", "/s", func(c *Ctx, req Value) Value {
		defer func() { panicked = recover() }()
		h(c)
		return nil
	})
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/s", nil))
	return w.Body.String(), panicked
}

// t116fuzzNotBuilt reports whether p is the "not built yet" stub panic.
func t116fuzzNotBuilt(p any) bool {
	e, ok := p.(*Error)
	return ok && e.Kind == KindInternal && strings.Contains(e.Message, "not built yet")
}

// t116fuzzParseAll parses every event in text with readSSE, the way
// FETCHNEXT does, and fails on anything but an end of stream.
func t116fuzzParseAll(t *testing.T, text string, maxItem int) []sseEvent {
	t.Helper()
	r := bufio.NewReader(strings.NewReader(text))
	var out []sseEvent
	last := ""
	for i := 0; i <= len(text)+1; i++ {
		ev, err := readSSE(r, maxItem, last)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return out
			}
			if errors.Is(err, errSSEItemTooLarge) {
				return out
			}
			t.Fatalf("readSSE(%q): unexpected error %v", text, err)
		}
		last = ev.ID
		out = append(out, ev)
	}
	t.Fatalf("readSSE(%q) did not stop", text)
	return nil
}

// t116fuzzLines is what a reader sees for s: CRLF and CR become LF.
func t116fuzzLines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// FuzzSSEEncode: whatever SSESEND is given, it sends exactly one event (never
// an extra one, never none), or it raises ?TYPE MISMATCH for an event or id
// with CR or LF and sends nothing (Requirement 18.1).
func FuzzSSEEncode(f *testing.F) {
	f.Add("hello", "", "", false)
	f.Add("a\nb", "tick", "7", false)
	f.Add("a\r\nb\rc", "tick", "7", false)
	f.Add("x\n\nevent: evil\ndata: y", "", "", false)
	f.Add("\n", "", "", false)
	f.Add("", "", "", false)
	f.Add("data: not a field", "msg", "1", false)
	f.Add("hi", "bad\nevent", "", false)
	f.Add("hi", "", "bad\rid", false)
	f.Add("hi", "ok", "id\x00nul", false)
	f.Add("line1\nline2", "", "", true)
	f.Add("\xff\xfe", "", "", true)
	f.Fuzz(func(t *testing.T, data, event, id string, asJSON bool) {
		var payload Value = data
		if asJSON {
			payload = MapOf("s", data)
		}
		args := []Value{}
		if event != "" || id != "" {
			args = append(args, event)
		}
		if id != "" {
			args = append(args, id)
		}
		body, p := t116fuzzServe(func(c *Ctx) { SSESend(c, payload, args...) })
		if t116fuzzNotBuilt(p) {
			t.Skip("SSESEND is not built yet (task 9.1)")
		}
		hasBreak := func(s string) bool { return strings.ContainsAny(s, "\r\n") }
		bad := (len(args) > 0 && hasBreak(event)) || (len(args) > 1 && hasBreak(id))
		events := t116fuzzParseAll(t, body, 0)
		if bad {
			e, ok := p.(*Error)
			if !ok || e.Kind != KindTypeMismatch {
				t.Fatalf("event %q id %q: panicked %v, want ?TYPE MISMATCH", event, id, p)
			}
			if len(events) != 0 {
				t.Fatalf("event %q id %q was rejected but sent %d events: %q", event, id, len(events), body)
			}
			return
		}
		if p != nil {
			t.Fatalf("SSESEND(%q, %q, %q) panicked: %v", data, event, id, p)
		}
		if len(events) != 1 {
			t.Fatalf("SSESEND(%q, %q, %q) gave %d events, want 1; wire: %q", data, event, id, len(events), body)
		}
		if !strings.HasSuffix(body, "\n\n") {
			t.Fatalf("event not terminated by a blank line: %q", body)
		}
		got := events[0]
		want := t116fuzzLines(data)
		if asJSON {
			want = JSONStringify(payload)
		}
		if got.Data != want {
			t.Fatalf("data = %q, want %q; wire: %q", got.Data, want, body)
		}
		if len(args) > 0 && event != "" && got.Event != event {
			t.Fatalf("event = %q, want %q; wire: %q", got.Event, event, body)
		}
		if len(args) > 1 && !strings.ContainsRune(id, 0) && got.ID != id {
			t.Fatalf("id = %q, want %q; wire: %q", got.ID, id, body)
		}
	})
}

// FuzzSSEParse: readSSE never panics, always stops, only fails with
// errSSEItemTooLarge, and yields events that follow the WHATWG rules.
func FuzzSSEParse(f *testing.F) {
	f.Add("data: hi\n\n", uint16(0))
	f.Add("event: tick\nid: 7\ndata: {\"n\":1}\n\n", uint16(0))
	f.Add("data: a\r\ndata: b\r\n\r\n", uint16(0))
	f.Add("data: a\rdata: b\r\r", uint16(0))
	f.Add(": ping\n\n: hi\ndata: x\n\n", uint16(0))
	f.Add("retry: 1500\ndata: x\n\n", uint16(0))
	f.Add("retry: 12x\ndata: x\n\n", uint16(0))
	f.Add("id: a\x00b\ndata: x\n\n", uint16(0))
	f.Add("\xef\xbb\xbfdata: bom\n\n", uint16(0))
	f.Add("data: unterminated", uint16(0))
	f.Add("data\n\n", uint16(0))
	f.Add("data: aaaaaaaaaa\n\n", uint16(4))
	f.Add(strings.Repeat("x", 100), uint16(8))
	f.Fuzz(func(t *testing.T, in string, max uint16) {
		maxItem := int(max)
		events := t116fuzzParseAll(t, in, maxItem)
		limit := maxItem
		if limit == 0 {
			limit = 1 << 20
		}
		for i, ev := range events {
			if ev.Event == "" {
				t.Fatalf("event %d has no name (want \"message\" at least): %+v", i, ev)
			}
			if strings.ContainsRune(ev.ID, 0) {
				t.Fatalf("event %d has an id with NUL: %q", i, ev.ID)
			}
			if ev.Retry < -1 {
				t.Fatalf("event %d retry = %d", i, ev.Retry)
			}
			if len(ev.Data) > limit {
				t.Fatalf("event %d data is %d bytes, over the %d limit", i, len(ev.Data), limit)
			}
			if m := ev.Value(); m == nil {
				t.Fatalf("event %d: Value() is nil", i)
			}
		}
		// An event needs a blank line after it, so there can never be more
		// events than blank lines.
		// A BOM at the start of a line is dropped, so "\n<BOM>\n" is blank too.
		blank := strings.Count(strings.ReplaceAll(t116fuzzLines(in), bom, ""), "\n\n") + 1
		if len(events) > blank {
			t.Fatalf("%d events from %d blank lines in %q", len(events), blank, in)
		}
	})
}

// FuzzNDJSONLine: STREAMLINE writes exactly one line (no embedded line break)
// holding the value as valid JSON (Requirement 19.3).
func FuzzNDJSONLine(f *testing.F) {
	f.Add("hello")
	f.Add("a\nb")
	f.Add("a\r\nb\rc")
	f.Add("\u2028\u2029")
	f.Add("")
	f.Add("\"quoted\" \\ back")
	f.Add("\x00\x01\x1f")
	f.Add("\xff\xfe")
	f.Add("{\"a\":1}\n{\"b\":2}")
	f.Fuzz(func(t *testing.T, s string) {
		for _, v := range []Value{s, MapOf("s", s, "n", int64(len(s))), nil} {
			body, p := t116fuzzServe(func(c *Ctx) { StreamLine(c, v) })
			if t116fuzzNotBuilt(p) {
				t.Skip("STREAMLINE is not built yet (task 10.1)")
			}
			if p != nil {
				t.Fatalf("STREAMLINE(%q) panicked: %v", s, p)
			}
			if !strings.HasSuffix(body, "\n") || strings.Count(body, "\n") != 1 || strings.Contains(body, "\r") {
				t.Fatalf("STREAMLINE(%q) wrote %q, want exactly one line ending in \\n", s, body)
			}
			line := strings.TrimSuffix(body, "\n")
			got := JSONParse(line)
			if !utf8.ValidString(s) {
				continue
			}
			switch want := v.(type) {
			case string:
				if got != want {
					t.Fatalf("round trip of %q gave %v", s, got)
				}
			case *Map:
				if JSONStringify(got) != JSONStringify(want) {
					t.Fatalf("round trip of %q gave %s, want %s", s, JSONStringify(got), JSONStringify(want))
				}
			case nil:
				if got != nil {
					t.Fatalf("round trip of NIL gave %v", got)
				}
			}
		}
	})
}
