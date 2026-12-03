package rt

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The stream state machine (realtime.go, task 9.0). The per-kind built-ins
// are stubs here; these tests drive c.beginStream directly.

// serveOnce registers h on GET /s (with optional middleware), serves one
// request, and returns the recorder. It re-panics what the handler panics.
func serveOnce(t *testing.T, r *http.Request, h Handler, mws ...Handler) *httptest.ResponseRecorder {
	t.Helper()
	a := NewApp("main.bas")
	for _, mw := range mws {
		a.Use(mw, "")
	}
	a.Route("GET", "/s", h)
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	return w
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	SetLogOutput(&syncWriter{mu: &sync.Mutex{}, buf: &buf})
	t.Cleanup(func() { SetLogOutput(os.Stdout) })
	return &buf
}

func TestStreamWritesHeadersAndBody(t *testing.T) {
	var finished int
	var s *stream
	mw := func(c *Ctx, req Value) Value {
		c.SetResponseHeader("X-From-Middleware", "yes")
		c.OnFinish(func(status int) { finished = status })
		return nil
	}
	w := serveOnce(t, httptest.NewRequest("GET", "/s", nil), func(c *Ctx, req Value) Value {
		s = c.beginStream("TEST", streamChunked, 201, MapOf("Content-Type", "text/plain"))
		if again := c.beginStream("TEST", streamChunked, 500, nil); again != s {
			t.Error("a second beginStream of the same kind started a new stream")
		}
		_ = s.Write([]byte("a"))
		_ = s.Write([]byte("b"))
		s.CountMessage()
		return "this value is ignored"
	}, mw)

	if w.Code != 201 || w.Body.String() != "ab" {
		t.Errorf("got %d %q, want 201 \"ab\"", w.Code, w.Body.String())
	}
	if got := w.Header().Get("X-From-Middleware"); got != "yes" {
		t.Errorf("middleware header = %q", got)
	}
	if got := w.Header().Get("Content-Type"); got != "text/plain" {
		t.Errorf("Content-Type = %q", got)
	}
	if !w.Flushed {
		t.Error("the stream was never flushed")
	}
	if finished != 201 {
		t.Errorf("OnFinish got %d, want 201", finished)
	}
	if s.Context().Err() == nil {
		t.Error("the stream's context is still live after the handler ended")
	}
	if s.Messages() != 1 || s.Kind() != streamChunked || s.Status() != 201 {
		t.Errorf("stream = %d messages, %s, %d", s.Messages(), s.Kind(), s.Status())
	}
}

func TestRespondBeforeStream(t *testing.T) {
	w := serveOnce(t, httptest.NewRequest("GET", "/s", nil), func(c *Ctx, req Value) Value {
		RespondNow(c, 401, MapOf("error", "NO"))
		c.beginStream("TEST", streamChunked, 200, nil)
		return nil
	})
	if w.Code != 401 || !strings.Contains(w.Body.String(), `"NO"`) {
		t.Errorf("got %d %q, want a normal 401", w.Code, w.Body.String())
	}
}

// RESPOND after the start is an ?HTTP ERROR (Requirement 21.3): logged, and the
// stream ends as after any error, so an SSE stream gets an error event. An SSE
// stream is used here because a streamed response would be aborted
// (TestErrorAfterChunkedStreamAborts).
func TestRespondAfterStream(t *testing.T) {
	logs := captureLog(t)
	w := serveOnce(t, httptest.NewRequest("GET", "/s", nil), func(c *Ctx, req Value) Value {
		s := c.beginStream("TEST", streamSSE, 200, nil)
		_ = s.Write([]byte("x"))
		RespondNow(c, 400, MapOf("error", "TOO LATE"))
		return nil
	})
	if body := w.Body.String(); w.Code != 200 || !strings.HasPrefix(body, "x") || strings.Contains(body, "TOO LATE") {
		t.Errorf("got %d %q: RESPOND after the start must not change the response", w.Code, body)
	}
	if !strings.Contains(logs.String(), "RESPOND after the response started streaming") {
		t.Errorf("no ?HTTP ERROR logged; log:\n%s", logs.String())
	}
}

func TestErrorAfterChunkedStreamAborts(t *testing.T) {
	captureLog(t)
	var finished int
	defer func() {
		if r := recover(); r != http.ErrAbortHandler {
			t.Fatalf("recovered %v, want http.ErrAbortHandler so the client sees a cut-off response", r)
		}
		if finished != 200 {
			t.Errorf("OnFinish got %d before the abort, want 200", finished)
		}
	}()
	serveOnce(t, httptest.NewRequest("GET", "/s", nil), func(c *Ctx, req Value) Value {
		c.OnFinish(func(status int) { finished = status })
		c.beginStream("TEST", streamChunked, 200, nil)
		panic(Errorf(KindUser, "boom"))
	})
}

func TestStreamKindsDoNotMix(t *testing.T) {
	var got *Error
	serveOnce(t, httptest.NewRequest("GET", "/s", nil), func(c *Ctx, req Value) Value {
		c.beginStream("SSESEND", streamSSE, 200, nil)
		defer func() { got = FromPanic(recover()) }()
		c.beginStream("STREAMWRITE", streamChunked, 200, nil)
		return nil
	})
	if got == nil || got.Kind != KindHTTP || !strings.Contains(got.Message, "already a SSE stream") {
		t.Errorf("mixing SSE and STREAM raised %v, want ?HTTP ERROR", got)
	}
}

func TestStreamOutsideHandler(t *testing.T) {
	for name, f := range map[string]func(c *Ctx){
		"beginStream": func(c *Ctx) { c.beginStream("SSESEND", streamSSE, 200, nil) },
		"CONNECTED":   func(c *Ctx) { Connected(c) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				e := FromPanic(recover())
				if e.Kind != KindHTTP || !strings.Contains(e.Message, "only works inside a ROUTE handler") {
					t.Errorf("got %v, want ?HTTP ERROR", e)
				}
			}()
			f(NewCtx(context.Background()))
		})
	}
}

func TestConnected(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var before, during, after bool
	serveOnce(t, httptest.NewRequest("GET", "/s", nil).WithContext(ctx), func(c *Ctx, req Value) Value {
		before = Connected(c)
		c.beginStream("TEST", streamChunked, 200, nil)
		during = Connected(c)
		cancel() // the client goes away
		after = Connected(c)
		return nil
	})
	if !before || !during || after {
		t.Errorf("CONNECTED before/during/after disconnect = %v/%v/%v, want true/true/false", before, during, after)
	}
}

func TestStreamHEAD(t *testing.T) {
	a := NewApp("main.bas")
	a.Route("GET", "/s", func(c *Ctx, req Value) Value {
		s := c.beginStream("TEST", streamChunked, 200, nil)
		// A HEAD response is complete once its headers are out, so the
		// request may already be cancelled; any other error is a bug.
		if err := s.Write([]byte("body")); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Write on a HEAD request: %v", err)
		}
		return nil
	})
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	res, err := http.Head(srv.URL + "/s")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Errorf("HEAD status %d", res.StatusCode)
	}
}

// closeCounter counts close calls, for tests that need exactly one.
type closeCounter struct{ n, code atomic.Int32 }

func (f *closeCounter) deliver(string, Value, string) bool { return true }
func (f *closeCounter) close(code int, _ string) {
	f.n.Add(1)
	f.code.Store(int32(code))
}

// A WebSocket's subscriber is attached after the handshake, so shutdown can
// run first. Either way it is closed with 1001, exactly once.
func TestStreamAttachAndShutdownInEitherOrder(t *testing.T) {
	for _, shutdownFirst := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		s := &stream{ctx: ctx, cancel: cancel}
		sub := &closeCounter{}
		if shutdownFirst {
			s.shutdown()
			s.attach(sub)
		} else {
			s.attach(sub)
			s.shutdown()
		}
		s.shutdown()
		if sub.n.Load() != 1 || sub.code.Load() != 1001 {
			t.Errorf("shutdown first %v: closed %d times with %d, want once with 1001", shutdownFirst, sub.n.Load(), sub.code.Load())
		}
	}
}

// TestStreamShutdown uses fakeSub from hub_test.go.
func TestStreamShutdown(t *testing.T) {
	sub := &fakeSub{}
	var s *stream
	serveOnce(t, httptest.NewRequest("GET", "/s", nil), func(c *Ctx, req Value) Value {
		s = c.beginStream("TEST", streamSSE, 200, nil)
		s.Sub = sub
		s.shutdown()
		s.shutdown() // only once
		if c.Context().Err() == nil {
			t.Error("shutdown did not cancel the handler's context")
		}
		panic(Errorf(KindUser, "an error after shutdown writes no error event"))
	})
	if code, reason := sub.code.Load(), sub.reason.Load(); code != 1001 || reason != "SERVER SHUTTING DOWN" {
		t.Errorf("subscriber closed with %d %v, want 1001", code, reason)
	}
}

func TestStreamOnEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s := &stream{ctx: ctx, cancel: cancel}
	var order []int
	s.OnEnd(func() { order = append(order, 1) })
	s.OnEnd(func() { order = append(order, 2) })
	s.end()
	s.end()
	if len(order) != 2 || order[0] != 2 || order[1] != 1 {
		t.Errorf("OnEnd ran %v, want [2 1] once", order)
	}
	if ctx.Err() == nil {
		t.Error("end did not cancel the context")
	}
}

// TestRealtimeStubs pins each built-in's owner: while a built-in is still a
// stub, its not-built message must name the right task. Once a track replaces
// the stub, the call no longer panics with that message and the row passes on
// its own, so no track needs to edit this file.
func TestRealtimeStubs(t *testing.T) {
	stubs := []struct {
		name, task string
		call       func(c *Ctx)
	}{
		{"SSESTART", "9.1", func(c *Ctx) { SSEStart(c) }},
		{"SSESEND", "9.1", func(c *Ctx) { SSESend(c, "x") }},
		{"SSEHOLD", "9.1", func(c *Ctx) { SSEHold(c) }},
		{"SUBSCRIBE", "9.2", func(c *Ctx) { Subscribe(c, "t") }},
		{"UNSUBSCRIBE", "9.2", func(c *Ctx) { Unsubscribe(c, "t") }},
		{"PUBLISH", "9.2", func(c *Ctx) { Publish(c, "t", 1) }},
		{"SSEEVENTS", "9.3", func(c *Ctx) { SSEEvents("data: x\n\n") }},
		{"STREAMREQUEST", "9.3", func(c *Ctx) { DoStreamRequest(c, "GET", "/", int64(10)) }},
		{"STREAMSTART", "10.1", func(c *Ctx) { StreamStart(c) }},
		{"STREAMWRITE", "10.1", func(c *Ctx) { StreamWrite(c, "x") }},
		{"STREAMLINE", "10.1", func(c *Ctx) { StreamLine(c, "x") }},
		{"FETCHOPEN", "10.2", func(c *Ctx) { FetchOpen(c, "http://example.test") }},
		{"FETCHNEXT", "10.2", func(c *Ctx) { FetchNext(c, "h") }},
		{"FETCHCLOSE", "10.2", func(c *Ctx) { FetchClose(c, "h") }},
		{"WSACCEPT", "11.1", func(c *Ctx) { WSAccept(c) }},
		{"WSRECEIVE", "11.1", func(c *Ctx) { WSReceive(c) }},
		{"WSSEND", "11.1", func(c *Ctx) { WSSend(c, "x") }},
		{"WSCLOSE", "11.1", func(c *Ctx) { WSClose(c) }},
		{"WSID", "11.1", func(c *Ctx) { WSID(c) }},
		{"WSCONNECT", "11.2", func(c *Ctx) { WSConnect(c, "/") }},
		{"WSCLIENTSEND", "11.2", func(c *Ctx) { WSClientSend(c, "c", "x") }},
		{"WSCLIENTRECEIVE", "11.2", func(c *Ctx) { WSClientReceive(c, "c") }},
		{"WSCLIENTCLOSE", "11.2", func(c *Ctx) { WSClientClose(c, "c") }},
	}
	for _, s := range stubs {
		t.Run(s.name, func(t *testing.T) {
			// A built SSEHOLD or WSRECEIVE waits for the client to go away.
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			serveOnce(t, httptest.NewRequest("GET", "/s", nil).WithContext(ctx), func(c *Ctx, req Value) Value {
				defer func() {
					r := recover()
					if r == nil {
						return
					}
					e := FromPanic(r)
					if !strings.Contains(e.Message, s.name+" is not built yet") {
						return // built (its own tests cover it), or it calls a stub that has its own row
					}
					want := s.name + " is not built yet (task " + s.task + " "
					if e.Kind != KindInternal || !strings.Contains(e.Message, want) {
						t.Errorf("got %v, want %q", e, want)
					}
				}()
				s.call(c)
				return nil
			})
		})
	}
}
