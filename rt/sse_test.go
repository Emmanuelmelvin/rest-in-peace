package rt

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func sseGet(t *testing.T, h Handler, mws ...Handler) *httptest.ResponseRecorder {
	t.Helper()
	return serveOnce(t, httptest.NewRequest("GET", "/s", nil), h, mws...)
}

// Requirement 18.1: the first SSESEND starts the stream and sends the event.
func TestSSESendStartsStream(t *testing.T) {
	mw := func(c *Ctx, req Value) Value {
		c.SetResponseHeader("Access-Control-Allow-Origin", "*")
		return nil
	}
	w := sseGet(t, func(c *Ctx, req Value) Value {
		SSESend(c, "hello")
		SSESend(c, MapOf("a", int64(1)), "tick", "7")
		return nil
	}, mw)
	if w.Code != 200 {
		t.Errorf("status %d", w.Code)
	}
	for k, v := range map[string]string{
		"Content-Type":                "text/event-stream",
		"Cache-Control":               "no-cache",
		"X-Accel-Buffering":           "no",
		"Access-Control-Allow-Origin": "*",
	} {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	want := "data: hello\n\nevent: tick\nid: 7\ndata: {\"a\":1}\n\n"
	if w.Body.String() != want {
		t.Errorf("body %q, want %q", w.Body.String(), want)
	}
	if !w.Flushed {
		t.Error("not flushed")
	}
}

// Requirement 18.1: line breaks in data cannot end the event early.
func TestSSEDataLineBreaks(t *testing.T) {
	w := sseGet(t, func(c *Ctx, req Value) Value {
		SSESend(c, "a\nb\r\nc\rd\n\nevent: evil")
		return nil
	})
	want := "data: a\ndata: b\ndata: c\ndata: d\ndata: \ndata: event: evil\n\n"
	if w.Body.String() != want {
		t.Errorf("body %q, want %q", w.Body.String(), want)
	}
	// The parser must see exactly one event.
	r := bufio.NewReader(strings.NewReader(w.Body.String()))
	ev, err := readSSE(r, 1<<20, "")
	if err != nil || ev.Event != "message" || ev.Data != "a\nb\nc\nd\n\nevent: evil" {
		t.Errorf("parsed %+v, %v", ev, err)
	}
}

// Requirement 18.1: CR or LF in event or id is ?TYPE MISMATCH ERROR, and
// nothing has been sent, so the handler can still respond.
func TestSSERejectsInjectedFields(t *testing.T) {
	for _, tc := range [][]Value{{"x\ny"}, {"x\ry"}, {"ok", "i\nd"}, {nil, "i\rd"}} {
		var got *Error
		w := sseGet(t, func(c *Ctx, req Value) Value {
			func() {
				defer func() { got = FromPanic(recover()) }()
				SSESend(c, "data", tc...)
			}()
			RespondNow(c, 400, MapOf("error", "BAD"))
			return nil
		})
		if got == nil || got.Kind != KindTypeMismatch {
			t.Errorf("%q: got %v, want ?TYPE MISMATCH ERROR", tc, got)
		}
		if w.Code != 400 {
			t.Errorf("%q: status %d, the stream must not have started", tc, w.Code)
		}
	}
}

// Requirement 18.2: SSESTART options.
func TestSSEStartOptions(t *testing.T) {
	w := sseGet(t, func(c *Ctx, req Value) Value {
		SSEStart(c, MapOf("retry", int64(3000), "headers", MapOf("X-Custom", "yes")))
		SSEStart(c) // starting twice is harmless
		SSESend(c, "x")
		return nil
	})
	if w.Header().Get("X-Custom") != "yes" {
		t.Errorf("headers %v", w.Header())
	}
	if w.Body.String() != "retry: 3000\n\ndata: x\n\n" {
		t.Errorf("body %q", w.Body.String())
	}
}

func TestSSEStartBadOptions(t *testing.T) {
	for _, o := range []Value{"x", MapOf("retry", "soon"), MapOf("retry", int64(-1)), MapOf("headers", "x")} {
		var got *Error
		sseGet(t, func(c *Ctx, req Value) Value {
			defer func() { got = FromPanic(recover()) }()
			SSEStart(c, o)
			return nil
		})
		if got == nil || got.Kind != KindTypeMismatch {
			t.Errorf("%v: got %v, want ?TYPE MISMATCH ERROR", o, got)
		}
	}
}

// Requirement 18.7 and 18.1: SSE cannot mix with another stream kind.
func TestSSEMixWithChunked(t *testing.T) {
	var got *Error
	sseGet(t, func(c *Ctx, req Value) Value {
		SSESend(c, "x")
		defer func() { got = FromPanic(recover()) }()
		c.beginStream("STREAMWRITE", streamChunked, 200, nil)
		return nil
	})
	if got == nil || got.Kind != KindHTTP {
		t.Errorf("got %v", got)
	}
}

// Requirement 18.7: a returned value is ignored.
func TestSSEReturnValueIgnored(t *testing.T) {
	w := sseGet(t, func(c *Ctx, req Value) Value {
		SSESend(c, "x")
		return MapOf("ignored", true)
	})
	if w.Body.String() != "data: x\n\n" {
		t.Errorf("body %q", w.Body.String())
	}
}

// Requirement 21.3: an error after the start sends event: error.
func TestSSEWriteError(t *testing.T) {
	captureLog(t)
	w := sseGet(t, func(c *Ctx, req Value) Value {
		SSESend(c, "x")
		panic(Errorf(KindUser, "secret detail"))
	})
	body := w.Body.String()
	if !strings.HasPrefix(body, "data: x\n\nevent: error\ndata: {\"error\":\"INTERNAL ERROR\",\"requestId\":") {
		t.Errorf("body %q", body)
	}
	if strings.Contains(body, "secret") {
		t.Errorf("error details leaked: %q", body)
	}
}

// Requirement 18.5: the heartbeat comment.
func TestSSEHeartbeat(t *testing.T) {
	old := sseHeartbeat
	sseHeartbeat = 10 * time.Millisecond
	defer func() { sseHeartbeat = old }()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	w := serveOnce(t, httptest.NewRequest("GET", "/s", nil).WithContext(ctx), func(c *Ctx, req Value) Value {
		SSEHold(c)
		return nil
	})
	if !strings.Contains(w.Body.String(), ": ping\n\n") {
		t.Errorf("body %q has no ping", w.Body.String())
	}
}

// Requirement 18.3 and 18.4: SSEHOLD returns when the client goes away.
func TestSSEHoldReturnsOnDisconnect(t *testing.T) {
	a := NewApp("main.bas")
	held := make(chan struct{})
	returned := make(chan struct{})
	a.Route("GET", "/s", func(c *Ctx, req Value) Value {
		SSESend(c, "first")
		close(held)
		SSEHold(c)
		if Connected(c) {
			t.Error("CONNECTED still TRUE after SSEHOLD returned")
		}
		close(returned)
		return nil
	})
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/s", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	line, _ := bufio.NewReader(res.Body).ReadString('\n')
	if line != "data: first\n" {
		t.Errorf("first line %q", line)
	}
	<-held
	cancel()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("SSEHOLD did not return within a second of the disconnect")
	}
}

// Requirement 18.3: SSEHOLD returns on shutdown.
func TestSSEHoldReturnsOnShutdown(t *testing.T) {
	var s *stream
	done := make(chan struct{})
	go func() {
		defer close(done)
		sseGet(t, func(c *Ctx, req Value) Value {
			s = c.sseStream("SSEHOLD")
			go func() {
				time.Sleep(20 * time.Millisecond)
				s.shutdown()
			}()
			SSEHold(c)
			return nil
		})
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("SSEHOLD ignored shutdown")
	}
}

// Requirement 21.1: the subscriber delivers published values as events.
func TestSSESubscriber(t *testing.T) {
	w := sseGet(t, func(c *Ctx, req Value) Value {
		s := c.sseStream("SUBSCRIBE")
		if s.Sub == nil {
			t.Fatal("Sub not set")
		}
		s.Sub.deliver("t", "hi", "")
		s.Sub.deliver("t", MapOf("n", int64(2)), "order")
		time.Sleep(50 * time.Millisecond) // the writer goroutine
		return nil
	})
	want := "event: message\ndata: hi\n\nevent: order\ndata: {\"n\":2}\n\n"
	if w.Body.String() != want {
		t.Errorf("body %q, want %q", w.Body.String(), want)
	}
}

// A subscriber with a full queue reports false instead of blocking.
func TestSSESubscriberQueueFull(t *testing.T) {
	block := make(chan struct{})
	a := NewApp("main.bas")
	var full bool
	a.Route("GET", "/s", func(c *Ctx, req Value) Value {
		s := c.sseStream("SUBSCRIBE")
		st := s.State.(*sseState)
		st.gate.Store(&block) // stall the writer
		for i := 0; i < sseQueueSize+10; i++ {
			if !s.Sub.deliver("t", "x", "") {
				full = true
				break
			}
		}
		close(block)
		return nil
	})
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/s", nil))
	if !full {
		t.Error("deliver never reported a full queue")
	}
}

// close ends the stream, so SSEHOLD returns.
func TestSSESubscriberClose(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		sseGet(t, func(c *Ctx, req Value) Value {
			s := c.sseStream("SUBSCRIBE")
			go s.Sub.close(1008, "SLOW")
			SSEHold(c)
			return nil
		})
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("close did not end the stream")
	}
}

func TestSSEOutsideHandler(t *testing.T) {
	for name, f := range map[string]func(c *Ctx){
		"SSESTART": func(c *Ctx) { SSEStart(c) },
		"SSESEND":  func(c *Ctx) { SSESend(c, "x") },
		"SSEHOLD":  func(c *Ctx) { SSEHold(c) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				e := FromPanic(recover())
				if e.Kind != KindHTTP {
					t.Errorf("got %v, want ?HTTP ERROR", e)
				}
			}()
			f(NewCtx(context.Background()))
		})
	}
}

// Requirement 18.5: a stream that keeps sending is not idle, so no ping.
func TestSSEHeartbeatOnlyWhenIdle(t *testing.T) {
	old := sseHeartbeat
	sseHeartbeat = 50 * time.Millisecond
	defer func() { sseHeartbeat = old }()

	w := sseGet(t, func(c *Ctx, req Value) Value {
		for i := 0; i < 10; i++ {
			SSESend(c, "x")
			time.Sleep(10 * time.Millisecond)
		}
		return nil
	})
	if strings.Contains(w.Body.String(), ": ping") {
		t.Errorf("pinged a busy stream: %q", w.Body.String())
	}
}

// Requirement 18.6: Last-Event-ID is an ordinary header.
func TestSSELastEventID(t *testing.T) {
	r := httptest.NewRequest("GET", "/s", nil)
	r.Header.Set("Last-Event-ID", "41")
	w := serveOnce(t, r, func(c *Ctx, req Value) Value {
		h, _ := req.(*Map).Get("headers")
		last, _ := h.(*Map).Get("last-event-id")
		SSESend(c, "resumed", "message", "42")
		SSESend(c, last)
		return nil
	})
	if w.Body.String() != "event: message\nid: 42\ndata: resumed\n\ndata: 41\n\n" {
		t.Errorf("body %q", w.Body.String())
	}
}

// Requirement 18.1: SSESEND counts each event for the stream logs.
func TestSSECountsMessages(t *testing.T) {
	var s *stream
	sseGet(t, func(c *Ctx, req Value) Value {
		SSESend(c, "a")
		SSESend(c, "b")
		s = c.currentStream()
		return nil
	})
	if s.Messages() != 2 {
		t.Errorf("Messages() = %d, want 2", s.Messages())
	}
}

// Requirement 18.2: "retry" may be a whole NUMBER as well as an INTEGER.
func TestSSEStartRetryNumber(t *testing.T) {
	w := sseGet(t, func(c *Ctx, req Value) Value {
		SSEStart(c, MapOf("retry", float64(1500)))
		return nil
	})
	if w.Body.String() != "retry: 1500\n\n" {
		t.Errorf("body %q", w.Body.String())
	}
}
