package rt

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Tests for FETCHOPEN, FETCHNEXT and FETCHCLOSE (Requirement 19.5).

func catchErr(f func()) (err *Error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	f()
	return nil
}

func streamServer(t *testing.T, contentType, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(200)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func openHandle(t *testing.T, c *Ctx, url string, opts ...Value) (*Map, string) {
	t.Helper()
	res := FetchOpen(c, url, opts...).(*Map)
	h, _ := res.Get("handle")
	hs, ok := h.(string)
	if !ok || hs == "" {
		t.Fatalf("handle = %#v, want a non-empty STRING", h)
	}
	return res, hs
}

// 19.5: FETCHOPEN returns {"status", "headers", "handle"}.
func TestFetchStreamOpenReturnsMap(t *testing.T) {
	srv := streamServer(t, "text/plain", "a\nb\n")
	c := newCtx()
	res, _ := openHandle(t, c, srv.URL)
	if st, _ := res.Get("status"); st != int64(200) {
		t.Errorf("status = %v, want 200", st)
	}
	hd, _ := res.Get("headers")
	hm, ok := hd.(*Map)
	if !ok {
		t.Fatalf("headers is %T, want *Map", hd)
	}
	if v, _ := hm.Get("content-type"); v != "text/plain" {
		t.Errorf("content-type = %v", v)
	}
}

// 19.5: text/event-stream gives {"event","data","id"} maps, NIL at the end.
func TestFetchStreamSSE(t *testing.T) {
	srv := streamServer(t, "text/event-stream",
		": hi\nid: 7\nevent: tick\ndata: one\n\ndata: two\ndata: lines\n\n")
	c := newCtx()
	_, h := openHandle(t, c, srv.URL)

	ev := FetchNext(c, h).(*Map)
	want := map[string]string{"event": "tick", "data": "one", "id": "7"}
	for k, w := range want {
		if v, _ := ev.Get(k); v != w {
			t.Errorf("first %s = %v, want %q", k, v, w)
		}
	}
	ev = FetchNext(c, h).(*Map)
	if v, _ := ev.Get("event"); v != "message" {
		t.Errorf("second event = %v, want message", v)
	}
	if v, _ := ev.Get("data"); v != "two\nlines" {
		t.Errorf("second data = %v", v)
	}
	if v, _ := ev.Get("id"); v != "7" {
		t.Errorf("second id = %v, want the carried-over 7", v)
	}
	if v := FetchNext(c, h); v != nil {
		t.Errorf("end of stream = %#v, want NIL", v)
	}
	if v := FetchNext(c, h); v != nil {
		t.Errorf("after the end = %#v, want NIL again", v)
	}
}

// 19.5: NDJSON and JSON Lines lines are parsed as JSON.
func TestFetchStreamNDJSON(t *testing.T) {
	for _, ct := range []string{"application/x-ndjson", "application/jsonl; charset=utf-8"} {
		srv := streamServer(t, ct, "{\"n\":1}\n\n[1,2]\r\n\"s\"\n")
		c := newCtx()
		_, h := openHandle(t, c, srv.URL)
		m, ok := FetchNext(c, h).(*Map)
		if !ok {
			t.Fatalf("%s: first item is not a MAP", ct)
		}
		if v, _ := m.Get("n"); v != int64(1) {
			t.Errorf("%s: n = %#v", ct, v)
		}
		if a, ok := FetchNext(c, h).(*Array); !ok || a.Len() != 2 {
			t.Errorf("%s: second item should be a 2-item ARRAY", ct)
		}
		if v := FetchNext(c, h); v != "s" {
			t.Errorf("%s: third = %#v, want \"s\"", ct, v)
		}
		if v := FetchNext(c, h); v != nil {
			t.Errorf("%s: end = %#v, want NIL", ct, v)
		}
	}
}

func TestFetchStreamNDJSONBadLine(t *testing.T) {
	srv := streamServer(t, "application/x-ndjson", "{oops\n")
	c := newCtx()
	_, h := openHandle(t, c, srv.URL)
	err := catchErr(func() { FetchNext(c, h) })
	if err == nil || err.Kind != KindHTTP {
		t.Fatalf("err = %v, want ?HTTP ERROR", err)
	}
}

// 19.5: any other type gives lines as STRINGs.
func TestFetchStreamLines(t *testing.T) {
	srv := streamServer(t, "text/plain", "one\r\n\ntwo\nlast")
	c := newCtx()
	_, h := openHandle(t, c, srv.URL)
	for _, want := range []string{"one", "", "two", "last"} {
		if v := FetchNext(c, h); v != want {
			t.Errorf("line = %#v, want %q", v, want)
		}
	}
	if v := FetchNext(c, h); v != nil {
		t.Errorf("end = %#v, want NIL", v)
	}
}

// 19.5: an item over 1 MB raises ?HTTP ERROR (line, and SSE event).
func TestFetchStreamItemCap(t *testing.T) {
	big := strings.Repeat("x", (1<<20)+10)
	for _, tc := range []struct{ ct, body string }{
		{"text/plain", big + "\n"},
		{"application/x-ndjson", big + "\n"},
		{"text/event-stream", "data: " + big + "\n\n"},
	} {
		srv := streamServer(t, tc.ct, tc.body)
		c := newCtx()
		_, h := openHandle(t, c, srv.URL)
		err := catchErr(func() { FetchNext(c, h) })
		if err == nil || err.Kind != KindHTTP {
			t.Errorf("%s: err = %v, want ?HTTP ERROR", tc.ct, err)
		}
	}
}

func TestFetchStreamItemAtCapIsAllowed(t *testing.T) {
	line := strings.Repeat("y", 1<<20)
	srv := streamServer(t, "text/plain", line+"\n")
	c := newCtx()
	_, h := openHandle(t, c, srv.URL)
	if v := FetchNext(c, h); v != line {
		t.Errorf("a 1 MB line should be returned whole, got %d bytes", len(fmt.Sprint(v)))
	}
}

// 19.5: same options as FETCH (method, headers, body, timeout).
func TestFetchStreamOptions(t *testing.T) {
	var gotMethod, gotHdr, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotHdr = r.Header.Get("X-Key")
		b := new(strings.Builder)
		buf := make([]byte, 64)
		for {
			n, err := r.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		gotBody = b.String()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok\n"))
	}))
	defer srv.Close()
	c := newCtx()
	_, h := openHandle(t, c, srv.URL, MapOf(
		"method", "post",
		"headers", MapOf("X-Key", "k1"),
		"body", MapOf("a", int64(1)),
	))
	if v := FetchNext(c, h); v != "ok" {
		t.Errorf("line = %#v", v)
	}
	if gotMethod != "POST" || gotHdr != "k1" || gotBody != `{"a":1}` {
		t.Errorf("method=%q hdr=%q body=%q", gotMethod, gotHdr, gotBody)
	}
}

func TestFetchStreamBadOptions(t *testing.T) {
	c := newCtx()
	for _, opts := range []Value{"x", MapOf("method", int64(1)), MapOf("headers", "h"), MapOf("timeout", "soon"), MapOf("timeout", int64(0))} {
		err := catchErr(func() { FetchOpen(c, "http://127.0.0.1:1/", opts) })
		if err == nil || err.Kind != KindTypeMismatch {
			t.Errorf("opts %v: err = %v, want ?TYPE MISMATCH ERROR", opts, err)
		}
	}
}

func TestFetchStreamUnreachable(t *testing.T) {
	c := newCtx()
	err := catchErr(func() { FetchOpen(c, "http://127.0.0.1:1/") })
	if err == nil || err.Kind != KindHTTP {
		t.Fatalf("err = %v, want ?HTTP ERROR", err)
	}
}

// The timeout covers waiting for the response headers, not the whole stream.
func TestFetchStreamTimeoutIsForHeaders(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	c := newCtx()
	err := catchErr(func() { FetchOpen(c, slow.URL, MapOf("timeout", 0.1)) })
	if err == nil || err.Kind != KindHTTP || !strings.Contains(err.Message, "timed out") {
		t.Fatalf("err = %v, want a timed-out ?HTTP ERROR", err)
	}

	// Body arrives after the timeout has passed: still readable.
	late := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte("late\n"))
	}))
	defer late.Close()
	_, h := openHandle(t, c, late.URL, MapOf("timeout", 0.1))
	if v := FetchNext(c, h); v != "late" {
		t.Errorf("late line = %#v, want \"late\"", v)
	}
}

// 19.5: FETCHCLOSE closes early; FETCHNEXT then returns NIL; closing twice is fine.
func TestFetchStreamCloseEarly(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("first\n"))
		w.(http.Flusher).Flush()
		<-r.Context().Done() // the client closing must cancel this
		close(done)
	}))
	defer srv.Close()
	c := newCtx()
	_, h := openHandle(t, c, srv.URL)
	if v := FetchNext(c, h); v != "first" {
		t.Fatalf("first = %#v", v)
	}
	if v := FetchClose(c, h); v != nil {
		t.Errorf("FETCHCLOSE returned %#v, want NIL", v)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("server never saw the client disconnect")
	}
	if v := FetchNext(c, h); v != nil {
		t.Errorf("after close = %#v, want NIL", v)
	}
	FetchClose(c, h) // second close is a no-op
}

func TestFetchStreamUnknownHandle(t *testing.T) {
	c := newCtx()
	for name, f := range map[string]func(){
		"next":  func() { FetchNext(c, "nope") },
		"close": func() { FetchClose(c, "nope") },
	} {
		err := catchErr(f)
		if err == nil || err.Kind != KindHTTP {
			t.Errorf("%s: err = %v, want ?HTTP ERROR", name, err)
		}
	}
}

// A handle belongs to the request that opened it.
func TestFetchStreamHandleIsPerCtx(t *testing.T) {
	srv := streamServer(t, "text/plain", "a\n")
	c1, c2 := newCtx(), newCtx()
	_, h := openHandle(t, c1, srv.URL)
	if err := catchErr(func() { FetchNext(c2, h) }); err == nil {
		t.Error("another Ctx used the handle without an error")
	}
}

// 19.5: streams still open when the request ends are closed automatically.
func TestFetchStreamAutoCloseAtRequestEnd(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(done)
	}))
	defer srv.Close()
	c := newCtx()
	_, h := openHandle(t, c, srv.URL)
	c.runOnFinish(200)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the stream stayed open after the request ended")
	}
	if _, ok := fetchSets.Load(c); ok {
		t.Error("the request's stream set was not released")
	}
	_ = h
}

// The request's own context ending (client gone, shutdown) ends the stream.
func TestFetchStreamParentCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	parent, cancel := context.WithCancel(context.Background())
	c := NewCtx(parent)
	_, h := openHandle(t, c, srv.URL)
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if v := FetchNext(c, h); v != nil {
		t.Errorf("after cancel = %#v, want NIL", v)
	}
}

// FETCHOPEN uses the fetchDialer hook (the playground's SSRF guard).
func TestFetchStreamUsesDialerHook(t *testing.T) {
	old := fetchDialer
	defer func() { fetchDialer = old }()
	called := false
	fetchDialer = func() http.RoundTripper {
		called = true
		return roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, fmt.Errorf("blocked by test guard")
		})
	}
	err := catchErr(func() { FetchOpen(newCtx(), "http://example.invalid/") })
	if !called {
		t.Error("fetchDialer was not used")
	}
	if err == nil || err.Kind != KindHTTP || !strings.Contains(err.Message, "blocked by test guard") {
		t.Errorf("err = %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
