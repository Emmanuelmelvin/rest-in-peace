package rt

import (
	"context"
	"testing"
	"time"
)

func TestStreamTestSSEEvents(t *testing.T) {
	text := ": hi\r\nevent: tick\nid: 7\ndata: a\ndata: b\n\ndata: second\n\ndata: dropped"
	arr, ok := SSEEvents(text).(*Array)
	if !ok {
		t.Fatalf("SSEEvents returned %T, want *Array", SSEEvents(text))
	}
	if got, want := ToString(arr), `[{"event":"tick","data":"a\nb","id":"7"},{"event":"message","data":"second","id":"7"}]`; got != want {
		t.Errorf("events = %s, want %s", got, want)
	}
	if got := ToString(SSEEvents("")); got != "[]" {
		t.Errorf("empty = %s", got)
	}
	if got := ToString(SSEEvents(": only a comment\n\n")); got != "[]" {
		t.Errorf("comment only = %s", got)
	}
}

// streamTestMode makes the build look like a rip test build for one test.
func streamTestMode(t *testing.T) {
	t.Helper()
	resetTests(t)
	testState.mu.Lock()
	testState.enabled = true
	testState.mu.Unlock()
}

func streamTestApp() *App {
	a := NewApp("main.bas")
	// A chunked stream that writes forever until the client leaves.
	a.Route("GET", "/forever", func(c *Ctx, req Value) Value {
		s := c.beginStream("STREAMSTART", streamChunked, 200, MapOf("Content-Type", "text/plain", "X-A", "1"))
		_ = s.Write([]byte("one\n"))
		<-s.Context().Done()
		return nil
	})
	// A stream that ends by itself.
	a.Route("GET", "/short", func(c *Ctx, req Value) Value {
		s := c.beginStream("STREAMSTART", streamChunked, 200, nil)
		_ = s.Write([]byte("a"))
		_ = s.Write([]byte("b"))
		return nil
	})
	a.Route("POST", "/echo", func(c *Ctx, req Value) Value {
		return MapOf("got", Get(req, "body"), "k", Get(Get(req, "headers"), "x-api-key"))
	})
	a.Route("GET", "/lines", func(c *Ctx, req Value) Value {
		s := c.beginStream("STREAMLINE", streamChunked, 200, MapOf("Content-Type", "application/x-ndjson"))
		_ = s.Write([]byte("{\"n\":1}\n"))
		return nil
	})
	a.Route("GET", "/plain", func(c *Ctx, req Value) Value { return MapOf("ok", true) })
	return a
}

func TestStreamTestStreamRequestDisconnects(t *testing.T) {
	streamTestMode(t)
	c := NewCtx(context.Background())
	c.app = streamTestApp()
	start := time.Now()
	r := AsMap(DoStreamRequest(c, "get", "/forever", int64(100)))
	if d := time.Since(start); d < 90*time.Millisecond || d > 3*time.Second {
		t.Errorf("took %v, want about 100ms", d)
	}
	if got := ToString(Get(r, "status")); got != "200" {
		t.Errorf("status = %s", got)
	}
	if got := ToString(Get(Get(r, "headers"), "x-a")); got != "1" {
		t.Errorf("x-a = %q", got)
	}
	if got, ok := Get(r, "body").(string); !ok || got != "one\n" {
		t.Errorf("body = %#v", Get(r, "body"))
	}
}

func TestStreamTestStreamRequestReturnsWhenHandlerEnds(t *testing.T) {
	streamTestMode(t)
	c := NewCtx(context.Background())
	c.app = streamTestApp()
	start := time.Now()
	r := AsMap(DoStreamRequest(c, "GET", "/short", int64(5000)))
	if time.Since(start) > 2*time.Second {
		t.Error("waited for the full ms although the handler had ended")
	}
	if got := Get(r, "body"); got != "ab" {
		t.Errorf("body = %#v", got)
	}
}

func TestStreamTestStreamRequestOrdinaryRoute(t *testing.T) {
	streamTestMode(t)
	c := NewCtx(context.Background())
	c.app = streamTestApp()
	r := AsMap(DoStreamRequest(c, "POST", "/echo", int64(500), MapOf("x", int64(1)), MapOf("x-api-key", "k")))
	if got := ToString(Get(r, "status")); got != "200" {
		t.Errorf("status = %s", got)
	}
	if got := ToString(Get(Get(r, "body"), "got")); got != `{"x":1}` {
		t.Errorf("body.got = %s", got)
	}
	r = AsMap(DoStreamRequest(c, "GET", "/nowhere", int64(100)))
	if got := ToString(Get(r, "status")); got != "404" {
		t.Errorf("404 = %s", got)
	}
}

func TestStreamTestStreamRequestErrors(t *testing.T) {
	streamTestMode(t)
	c := NewCtx(context.Background())
	c.app = streamTestApp()
	for name, f := range map[string]func(){
		"ms not a number": func() { DoStreamRequest(c, "GET", "/short", "soon") },
		"ms negative":     func() { DoStreamRequest(c, "GET", "/short", int64(-1)) },
		"bad path":        func() { DoStreamRequest(c, "GET", "short", int64(10)) },
		"bad method":      func() { DoStreamRequest(c, " ", "/short", int64(10)) },
		"bad headers":     func() { DoStreamRequest(c, "GET", "/short", int64(10), nil, "x") },
	} {
		t.Run(name, func(t *testing.T) {
			if e := expectPanic(t, f); e.Kind != KindTypeMismatch {
				t.Errorf("kind = %v, want type mismatch (%v)", e.Kind, e)
			}
		})
	}
}

func TestStreamTestStreamRequestOutsideRipTest(t *testing.T) {
	c := NewCtx(context.Background())
	c.app = streamTestApp()
	e := expectPanic(t, func() { DoStreamRequest(c, "GET", "/short", int64(10)) })
	if e.Kind != KindHTTP {
		t.Errorf("kind = %v, want HTTP (%v)", e.Kind, e)
	}
	// SSEEVENTS only parses text, so it works anywhere.
	if got := ToString(SSEEvents("data: x\n\n")); got != `[{"event":"message","data":"x","id":""}]` {
		t.Errorf("SSEEVENTS outside rip test = %s", got)
	}
}

func TestStreamTestStreamRequestHandlerPanics(t *testing.T) {
	streamTestMode(t)
	a := NewApp("main.bas")
	a.Route("GET", "/abort", func(c *Ctx, req Value) Value {
		s := c.beginStream("STREAMSTART", streamChunked, 200, nil)
		_ = s.Write([]byte("partial"))
		panic(Errorf(KindHTTP, "boom"))
	})
	c := NewCtx(context.Background())
	c.app = a
	r := AsMap(DoStreamRequest(c, "GET", "/abort", int64(1000)))
	if got := Get(r, "body"); got != "partial" {
		t.Errorf("body = %#v, want what arrived before the stream was cut off", got)
	}
}

func TestStreamTestStreamRequestKeepsNDJSONAsText(t *testing.T) {
	streamTestMode(t)
	c := NewCtx(context.Background())
	c.app = streamTestApp()
	// One NDJSON line is valid JSON, but a stream body stays a STRING so a
	// test can SPLIT it into lines whatever their number.
	r := AsMap(DoStreamRequest(c, "GET", "/lines", float64(500)))
	if got, ok := Get(r, "body").(string); !ok || got != "{\"n\":1}\n" {
		t.Errorf("body = %#v", Get(r, "body"))
	}
	// An ordinary JSON route is still parsed, like REQUEST.
	r = AsMap(DoStreamRequest(c, "GET", "/plain", 1.5))
	if got := ToString(Get(r, "body")); got != `{"ok":true}` {
		t.Errorf("plain body = %s", got)
	}
}
