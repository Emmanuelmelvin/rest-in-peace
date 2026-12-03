package rt

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Streamed responses (Requirement 19.1–19.4, task 10.1). Each test names the
// acceptance criterion it covers.

func streamedGet(t *testing.T, method string, h Handler, mws ...Handler) *httptest.ResponseRecorder {
	t.Helper()
	return serveOnce(t, httptest.NewRequest(method, "/s", nil), h, mws...)
}

// 19.1: defaults, status and headers.
func TestStreamedStartDefaults(t *testing.T) {
	w := streamedGet(t, "GET", func(c *Ctx, req Value) Value {
		StreamStart(c)
		StreamWrite(c, "hi")
		return nil
	})
	if w.Code != 200 || w.Body.String() != "hi" {
		t.Errorf("got %d %q", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestStreamedStartStatusAndHeaders(t *testing.T) {
	w := streamedGet(t, "GET", func(c *Ctx, req Value) Value {
		StreamStart(c, int64(202), MapOf("content-type", "text/csv", "X-Export", "orders"))
		StreamWrite(c, "a,b\n")
		return nil
	}, func(c *Ctx, req Value) Value {
		c.SetResponseHeader("X-From-Middleware", "yes")
		return nil
	})
	if w.Code != 202 {
		t.Errorf("status = %d", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "text/csv" {
		t.Errorf("Content-Type = %q, want the caller's", got)
	}
	if w.Header().Get("X-Export") != "orders" || w.Header().Get("X-From-Middleware") != "yes" {
		t.Errorf("headers = %v", w.Header())
	}
}

func TestStreamedStartRejectsBadArguments(t *testing.T) {
	for name, args := range map[string][]Value{
		"status text":   {"ok"},
		"status 99":     {int64(99)},
		"status 600":    {int64(600)},
		"headers array": {int64(200), ArrayOf()},
	} {
		t.Run(name, func(t *testing.T) {
			var got any
			streamedGet(t, "GET", func(c *Ctx, req Value) Value {
				defer func() { got = recover() }()
				StreamStart(c, args...)
				return nil
			})
			e, ok := got.(*Error)
			if !ok || e.Kind != KindTypeMismatch {
				t.Errorf("recovered %v, want ?TYPE MISMATCH ERROR", got)
			}
		})
	}
}

// 19.2: strings as-is, anything else as JSON, auto-start with defaults.
func TestStreamedWriteStringsAndJSON(t *testing.T) {
	w := streamedGet(t, "GET", func(c *Ctx, req Value) Value {
		StreamWrite(c, "line one\n")
		StreamWrite(c, int64(42))
		StreamWrite(c, MapOf("a", int64(1)))
		StreamWrite(c, nil)
		return nil
	})
	if want := "line one\n42{\"a\":1}null"; w.Body.String() != want {
		t.Errorf("body = %q, want %q", w.Body.String(), want)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if !w.Flushed {
		t.Error("not flushed")
	}
}

// 19.2 and 19.3: each chunk reaches the client while the handler is still
// running, so it was flushed before STREAMWRITE/STREAMLINE returned.
func TestStreamedFlushesBeforeReturn(t *testing.T) {
	for name, write := range map[string]func(c *Ctx){
		"STREAMWRITE": func(c *Ctx) { StreamWrite(c, "first\n") },
		"STREAMLINE":  func(c *Ctx) { StreamLine(c, "first") },
	} {
		t.Run(name, func(t *testing.T) {
			release := make(chan struct{})
			a := NewApp("main.bas")
			a.Route("GET", "/s", func(c *Ctx, req Value) Value {
				write(c)
				select {
				case <-release:
				case <-time.After(5 * time.Second):
				}
				return nil
			})
			srv := httptest.NewServer(a.Handler())
			defer srv.Close()
			defer close(release)

			resp, err := http.Get(srv.URL + "/s")
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			done := make(chan string, 1)
			go func() {
				line, _ := bufio.NewReader(resp.Body).ReadString('\n')
				done <- line
			}()
			select {
			case line := <-done:
				if !strings.Contains(line, "first") {
					t.Errorf("first chunk = %q", line)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("the first chunk did not arrive while the handler was running")
			}
		})
	}
}

// 19.3: NDJSON.
func TestStreamedLineNDJSON(t *testing.T) {
	var s *stream
	w := streamedGet(t, "GET", func(c *Ctx, req Value) Value {
		StreamLine(c, MapOf("id", int64(1), "note", "a\nb"))
		StreamLine(c, "text")
		StreamLine(c, ArrayOf())
		s = c.stream
		return nil
	})
	want := "{\"id\":1,\"note\":\"a\\nb\"}\n\"text\"\n[]\n"
	if w.Body.String() != want {
		t.Errorf("body = %q, want %q", w.Body.String(), want)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/x-ndjson" {
		t.Errorf("Content-Type = %q", ct)
	}
	if s.Messages() != 3 {
		t.Errorf("messages = %d, want 3", s.Messages())
	}
}

func TestStreamedLineAfterStartKeepsContentType(t *testing.T) {
	w := streamedGet(t, "GET", func(c *Ctx, req Value) Value {
		StreamStart(c)
		StreamLine(c, int64(1))
		return nil
	})
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
}

// 19.4: no mixing with SSE, either order.
func TestStreamedMixingWithSSE(t *testing.T) {
	for name, f := range map[string]func(c *Ctx){
		"SSE then STREAMWRITE": func(c *Ctx) {
			c.beginStream("SSESEND", streamSSE, 200, nil)
			StreamWrite(c, "x")
		},
		"SSE then STREAMLINE": func(c *Ctx) {
			c.beginStream("SSESEND", streamSSE, 200, nil)
			StreamLine(c, "x")
		},
		"SSE then STREAMSTART": func(c *Ctx) {
			c.beginStream("SSESEND", streamSSE, 200, nil)
			StreamStart(c)
		},
		"STREAMWRITE then SSE": func(c *Ctx) {
			StreamWrite(c, "x")
			c.beginStream("SSESEND", streamSSE, 200, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			var got any
			streamedGet(t, "GET", func(c *Ctx, req Value) Value {
				defer func() { got = recover() }()
				f(c)
				return nil
			})
			e, ok := got.(*Error)
			if !ok || e.Kind != KindHTTP || !strings.Contains(e.Message, "one response streams one way only") {
				t.Errorf("recovered %v, want ?HTTP ERROR with a hint", got)
			}
		})
	}
}

// Outside a ROUTE handler.
func TestStreamedOutsideHandler(t *testing.T) {
	for name, f := range map[string]func(c *Ctx){
		"STREAMSTART": func(c *Ctx) { StreamStart(c) },
		"STREAMWRITE": func(c *Ctx) { StreamWrite(c, "x") },
		"STREAMLINE":  func(c *Ctx) { StreamLine(c, "x") },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				e, ok := recover().(*Error)
				if !ok || e.Kind != KindHTTP || !strings.Contains(e.Message, name) {
					t.Errorf("want ?HTTP ERROR naming %s, got %v", name, e)
				}
			}()
			f(NewCtx(t.Context()))
		})
	}
}

// HEAD: headers are sent, the body is discarded, nothing fails.
func TestStreamedHead(t *testing.T) {
	w := streamedGet(t, "HEAD", func(c *Ctx, req Value) Value {
		StreamWrite(c, "body")
		StreamLine(c, int64(1))
		return nil
	})
	if w.Code != 200 {
		t.Errorf("status = %d", w.Code)
	}
}

// A real server: chunked transfer, HEAD without a body, and no panic from the
// discarded writes.
func TestStreamedOverHTTP(t *testing.T) {
	a := NewApp("main.bas")
	a.Route("GET", "/s", func(c *Ctx, req Value) Value {
		StreamLine(c, MapOf("n", int64(1)))
		StreamLine(c, MapOf("n", int64(2)))
		return nil
	})
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/s")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "{\"n\":1}\n{\"n\":2}\n" {
		t.Errorf("body = %q", body)
	}
	if len(resp.TransferEncoding) != 1 || resp.TransferEncoding[0] != "chunked" {
		t.Errorf("TransferEncoding = %v, want chunked", resp.TransferEncoding)
	}

	resp, err = http.Head(srv.URL + "/s")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("HEAD status = %d", resp.StatusCode)
	}
}

// An error after the start cuts the response off instead of ending it cleanly.
func TestStreamedErrorAborts(t *testing.T) {
	captureLog(t)
	a := NewApp("main.bas")
	a.Route("GET", "/s", func(c *Ctx, req Value) Value {
		StreamWrite(c, "partial")
		panic(Errorf(KindHTTP, "boom"))
	})
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/s")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err == nil {
		t.Errorf("read %q to a clean end; want a cut-off response", body)
	}
	if resp.StatusCode != 200 {
		t.Errorf("status = %d, want the 200 already sent", resp.StatusCode)
	}
}

// A client that has gone: writes stop quietly and CONNECTED turns FALSE.
func TestStreamedWriteAfterDisconnect(t *testing.T) {
	var connected any
	var body string
	r := httptest.NewRequest("GET", "/s", nil)
	ctx, cancel := context.WithCancel(r.Context())
	r = r.WithContext(ctx)
	w := serveOnce(t, r, func(c *Ctx, req Value) Value {
		StreamWrite(c, "a")
		cancel()
		StreamWrite(c, "b")
		StreamLine(c, "c")
		connected = Connected(c)
		return nil
	})
	body = w.Body.String()
	if connected != false {
		t.Errorf("CONNECTED() = %v, want FALSE", connected)
	}
	if body != "a" {
		t.Errorf("body = %q, want only what was written before the disconnect", body)
	}
}
