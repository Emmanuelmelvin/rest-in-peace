package rt

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// WebSockets (Requirement 20, task 11.1). The tests run a real server over
// App.Handler and talk to it with the websocket client. hub.go (9.2) and
// ws_policy.go (11.3) may still be stubs, so nothing here depends on them.

// wsServe serves h on GET /ws, with optional middleware, and returns the
// ws:// URL. done is closed when the request has finished: the handler has
// returned, the stream has ended and its errors are logged.
func wsServe(t *testing.T, h Handler, mws ...Handler) (url string, done <-chan struct{}) {
	t.Helper()
	ch := make(chan struct{})
	var once sync.Once
	a := NewApp("main.bas")
	for _, mw := range mws {
		a.Use(mw, "")
	}
	a.Route("GET", "/ws", func(c *Ctx, req Value) Value {
		c.OnFinish(func(int) { once.Do(func() { close(ch) }) })
		return h(c, req)
	})
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws", ch
}

func wsDial(t *testing.T, url string, header http.Header) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

func wsRead(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, b, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("got a %v message, want text", typ)
	}
	return string(b)
}

func wsWrite(t *testing.T, conn *websocket.Conn, typ websocket.MessageType, msg string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Write(ctx, typ, []byte(msg)); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// wsExpectClose reads until the server closes, and checks the close frame.
func wsExpectClose(t *testing.T, conn *websocket.Conn, code websocket.StatusCode, reason string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, msg, err := conn.Read(ctx)
		if err == nil {
			t.Logf("message before the close: %q", msg)
			continue
		}
		var ce websocket.CloseError
		if !errors.As(err, &ce) {
			t.Fatalf("got %v, want a close frame with %d", err, code)
		}
		if ce.Code != code || (reason != "*" && ce.Reason != reason) {
			t.Fatalf("closed with %d %q, want %d %q", ce.Code, ce.Reason, code, reason)
		}
		return
	}
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler did not return")
	}
}

// wsRecover runs f and returns the *Error it raised, or nil.
func wsRecover(f func()) (e *Error) {
	defer func() {
		if r := recover(); r != nil {
			e = FromPanic(r)
		}
	}()
	f()
	return nil
}

// 20.1: WSACCEPT upgrades and returns the id; WSID returns it too, and a
// second WSACCEPT returns the same connection.
func TestWSAcceptReturnsID(t *testing.T) {
	url, done := wsServe(t, func(c *Ctx, req Value) Value {
		id := WSAccept(c)
		if again := WSAccept(c); again != id {
			t.Errorf("a second WSACCEPT returned %q, want %q", again, id)
		}
		WSSend(c, id)
		WSSend(c, WSID(c))
		return nil
	})
	conn := wsDial(t, url, nil)
	id := wsRead(t, conn)
	if id == "" {
		t.Fatal("WSACCEPT returned an empty id")
	}
	if got := wsRead(t, conn); got != id {
		t.Errorf("WSID = %q, want %q", got, id)
	}
	wsExpectClose(t, conn, websocket.StatusNormalClosure, "")
	waitDone(t, done)
}

// 20.1: a plain request gets 426, and the handler ends there.
func TestWSAcceptNotAnUpgrade(t *testing.T) {
	reached := false
	w := serveOnce(t, httptest.NewRequest("GET", "/s", nil), func(c *Ctx, req Value) Value {
		WSAccept(c)
		reached = true
		return nil
	})
	if w.Code != http.StatusUpgradeRequired {
		t.Errorf("status = %d, want 426", w.Code)
	}
	if got := strings.TrimSpace(w.Body.String()); got != `{"error":"EXPECTED A WEBSOCKET UPGRADE"}` {
		t.Errorf("body = %s", got)
	}
	if reached {
		t.Error("the handler went on after WSACCEPT refused the request")
	}
}

// 20.1: middleware and a RESPOND before WSACCEPT work as on any route.
func TestWSAcceptAfterMiddlewareAndRespond(t *testing.T) {
	guard := func(c *Ctx, req Value) Value {
		if Header(c, "x-api-key") != "k" {
			RespondNow(c, 401, MapOf("error", "WHO GOES THERE"))
		}
		return nil
	}
	url, _ := wsServe(t, func(c *Ctx, req Value) Value {
		if Header(c, "x-room") == "closed" {
			RespondNow(c, 404, MapOf("error", "NO SUCH ROOM"))
		}
		WSAccept(c)
		WSSend(c, "in")
		return nil
	}, guard)

	for _, tc := range []struct {
		name   string
		header http.Header
		want   int
	}{
		{"middleware", http.Header{}, 401},
		{"handler", http.Header{"X-Api-Key": {"k"}, "X-Room": {"closed"}}, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, resp, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{HTTPHeader: tc.header})
			if err == nil {
				t.Fatal("the upgrade succeeded")
			}
			if resp == nil || resp.StatusCode != tc.want {
				t.Fatalf("got %v %v, want %d", resp, err, tc.want)
			}
		})
	}
	conn := wsDial(t, url, http.Header{"X-Api-Key": {"k"}})
	if got := wsRead(t, conn); got != "in" {
		t.Errorf("got %q", got)
	}
}

// 20.1: by default a browser origin must be the same host.
func TestWSAcceptOrigin(t *testing.T) {
	url, _ := wsServe(t, func(c *Ctx, req Value) Value {
		WSAccept(c)
		WSSend(c, "ok")
		return nil
	})
	_, resp, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example"}}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin upgrade: got %v %v, want 403", resp, err)
	}
	host := strings.TrimPrefix(strings.TrimSuffix(url, "/ws"), "ws://")
	conn := wsDial(t, url, http.Header{"Origin": {"http://" + host}})
	if got := wsRead(t, conn); got != "ok" {
		t.Errorf("same-origin upgrade: got %q", got)
	}
}

// 20.2: WSRECEIVE returns text messages in order, then NIL once the client
// has closed. 20.3: a STRING goes as-is, anything else as JSON.
func TestWSReceiveAndSend(t *testing.T) {
	var got []Value
	var s *stream
	url, done := wsServe(t, func(c *Ctx, req Value) Value {
		WSAccept(c)
		s = c.currentStream()
		for {
			m := WSReceive(c)
			got = append(got, m)
			if m == nil {
				return nil
			}
			WSSend(c, MapOf("echo", m, "n", int64(len(got))))
		}
	})
	conn := wsDial(t, url, nil)
	wsWrite(t, conn, websocket.MessageText, "hello")
	if m := wsRead(t, conn); m != `{"echo":"hello","n":1}` {
		t.Errorf("got %s", m)
	}
	wsWrite(t, conn, websocket.MessageText, "ünïcode")
	if m := wsRead(t, conn); m != `{"echo":"ünïcode","n":2}` {
		t.Errorf("got %s", m)
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")
	waitDone(t, done)
	if len(got) != 3 || got[0] != "hello" || got[1] != "ünïcode" || got[2] != nil {
		t.Errorf("WSRECEIVE returned %v", got)
	}
	if n := s.Messages(); n != 4 {
		t.Errorf("counted %d messages, want 4 (2 in, 2 out)", n)
	}
	if s.Context().Err() == nil {
		t.Error("the stream's context is live after the connection closed")
	}
}

// 20.2: messages that arrived before the client closed are not lost.
func TestWSReceiveAfterClientClosed(t *testing.T) {
	var got []Value
	ready := make(chan struct{})
	url, done := wsServe(t, func(c *Ctx, req Value) Value {
		WSAccept(c)
		<-ready // the client has sent and closed by now
		for range 3 {
			got = append(got, WSReceive(c))
		}
		return nil
	})
	conn := wsDial(t, url, nil)
	wsWrite(t, conn, websocket.MessageText, "last")
	wsWrite(t, conn, websocket.MessageText, "words")
	_ = conn.Close(websocket.StatusNormalClosure, "")
	close(ready)
	waitDone(t, done)
	if len(got) != 3 || got[0] != "last" || got[1] != "words" || got[2] != nil {
		t.Errorf("WSRECEIVE returned %v, want [last words <nil>]", got)
	}
}

// 20.3: WSSEND with an id works from any goroutine, never interleaves, and
// returns FALSE for an unknown or closed connection. The queued messages are
// all sent before the 1000 close.
func TestWSSendByIDFromManyGoroutines(t *testing.T) {
	const senders, each = 10, 20
	ids := make(chan string, 1)
	url, done := wsServe(t, func(c *Ctx, req Value) Value {
		id := WSAccept(c)
		var wg sync.WaitGroup
		for g := range senders {
			wg.Add(1)
			go func() {
				defer wg.Done()
				bg := NewCtx(nil) // like EVERY or SPAWN: not a request
				for n := range each {
					if !WSSend(bg, MapOf("g", int64(g), "n", int64(n), "pad", strings.Repeat("x", 1000)), id) {
						t.Error("WSSEND by id returned FALSE on an open connection")
					}
				}
			}()
		}
		wg.Wait()
		ids <- id
		return nil
	})
	conn := wsDial(t, url, nil)
	conn.SetReadLimit(1 << 20)
	seen := map[[2]int64]bool{}
	for range senders * each {
		var m struct {
			G, N int64
			Pad  string
		}
		raw := wsRead(t, conn)
		if err := json.Unmarshal([]byte(raw), &m); err != nil || len(m.Pad) != 1000 {
			t.Fatalf("a message was cut or interleaved: %.80s… (%v)", raw, err)
		}
		seen[[2]int64{m.G, m.N}] = true
	}
	if len(seen) != senders*each {
		t.Errorf("got %d distinct messages, want %d", len(seen), senders*each)
	}
	wsExpectClose(t, conn, websocket.StatusNormalClosure, "")
	waitDone(t, done)
	id := <-ids
	if WSSend(NewCtx(nil), "late", id) {
		t.Error("WSSEND to a closed connection returned TRUE")
	}
	if WSSend(NewCtx(nil), "x", "no-such-connection") || WSSend(NewCtx(nil), "x", nil) {
		t.Error("WSSEND to an unknown connection returned TRUE")
	}
}

// 20.4: WSCLOSE closes with 1000 by default, or the code and reason given;
// WSRECEIVE then returns NIL and WSSEND returns FALSE.
func TestWSClose(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []Value
		code   websocket.StatusCode
		reason string
	}{
		{"default", nil, 1000, ""},
		{"code and reason", []Value{int64(4000), "GAME OVER"}, 4000, "GAME OVER"},
		{"long reason", []Value{int64(1008), strings.Repeat("é", 100)}, 1008, strings.Repeat("é", 61)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var after Value = "unset"
			var sent bool
			url, done := wsServe(t, func(c *Ctx, req Value) Value {
				WSAccept(c)
				WSSend(c, "bye")
				WSClose(c, tc.args...)
				after = WSReceive(c)
				sent = WSSend(c, "too late")
				return nil
			})
			conn := wsDial(t, url, nil)
			if got := wsRead(t, conn); got != "bye" {
				t.Errorf("got %q before the close", got)
			}
			wsExpectClose(t, conn, tc.code, tc.reason)
			waitDone(t, done)
			if after != nil || sent {
				t.Errorf("after WSCLOSE: WSRECEIVE = %v, WSSEND = %v", after, sent)
			}
		})
	}
}

func TestWSCloseRejectsBadCodes(t *testing.T) {
	for _, code := range []Value{int64(999), int64(1005), int64(1006), int64(1015), int64(2000), int64(5000), "x"} {
		var e *Error
		url, done := wsServe(t, func(c *Ctx, req Value) Value {
			WSAccept(c)
			e = wsRecover(func() { WSClose(c, code) })
			return nil
		})
		conn := wsDial(t, url, nil)
		wsExpectClose(t, conn, websocket.StatusNormalClosure, "")
		waitDone(t, done)
		if e == nil || e.Kind != KindTypeMismatch {
			t.Errorf("WSCLOSE(%v): got %v, want ?TYPE MISMATCH ERROR", code, e)
		}
	}
}

// 20.5: a message over the cap closes with 1009, a binary one with 1003.
func TestWSMessageLimits(t *testing.T) {
	for _, tc := range []struct {
		name string
		typ  websocket.MessageType
		msg  string
		code websocket.StatusCode
	}{
		{"too big", websocket.MessageText, strings.Repeat("x", int(wsMaxMessageBytes())+1), websocket.StatusMessageTooBig},
		{"binary", websocket.MessageBinary, "\x00\x01", websocket.StatusUnsupportedData},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got Value = "unset"
			url, done := wsServe(t, func(c *Ctx, req Value) Value {
				WSAccept(c)
				got = WSReceive(c)
				return nil
			})
			conn := wsDial(t, url, nil)
			wsWrite(t, conn, tc.typ, tc.msg)
			wsExpectClose(t, conn, tc.code, "*")
			waitDone(t, done)
			if got != nil {
				t.Errorf("WSRECEIVE = %.20v, want NIL", got)
			}
		})
	}

	t.Run("at the cap", func(t *testing.T) {
		url, _ := wsServe(t, func(c *Ctx, req Value) Value {
			WSAccept(c)
			WSSend(c, int64(len(ToString(WSReceive(c)))))
			return nil
		})
		conn := wsDial(t, url, nil)
		wsWrite(t, conn, websocket.MessageText, strings.Repeat("x", int(wsMaxMessageBytes())))
		if got := wsRead(t, conn); got != "65536" {
			t.Errorf("got %s", got)
		}
	})
}

// 20.6: the runtime pings, and closes a connection whose client stops
// answering. The timings come from wsKeepalive, shortened here.
func TestWSKeepalive(t *testing.T) {
	old := wsKeepaliveTimes
	wsKeepaliveTimes = func() (time.Duration, time.Duration) { return 20 * time.Millisecond, 100 * time.Millisecond }
	t.Cleanup(func() { wsKeepaliveTimes = old })

	t.Run("answering client stays", func(t *testing.T) {
		url, _ := wsServe(t, func(c *Ctx, req Value) Value {
			WSAccept(c)
			WSSend(c, WSReceive(c))
			return nil
		})
		conn := wsDial(t, url, nil)
		got := make(chan string, 1)
		go func() { // a reading client answers pings
			_, b, _ := conn.Read(context.Background())
			got <- string(b)
		}()
		time.Sleep(300 * time.Millisecond) // many ping rounds
		wsWrite(t, conn, websocket.MessageText, "still here")
		select {
		case m := <-got:
			if m != "still here" {
				t.Errorf("got %q", m)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no echo")
		}
	})

	t.Run("silent client is dropped", func(t *testing.T) {
		var got Value = "unset"
		url, done := wsServe(t, func(c *Ctx, req Value) Value {
			WSAccept(c)
			got = WSReceive(c)
			return nil
		})
		wsDial(t, url, nil) // never reads, so never answers a ping
		waitDone(t, done)
		if got != nil {
			t.Errorf("WSRECEIVE = %v, want NIL", got)
		}
	})
}

// 20.7: an error after WSACCEPT is logged with the request id and closes
// with 1011 and no details; so does a RESPOND after it.
func TestWSErrorAfterAccept(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(c *Ctx)
		want string
	}{
		{"error", func(c *Ctx) { panic(Errorf(KindUser, "THE GHOST BIT ME")) }, "THE GHOST BIT ME"},
		{"respond", func(c *Ctx) { RespondNow(c, 400, "no") }, "RESPOND after the response started streaming"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLog(t)
			url, done := wsServe(t, func(c *Ctx, req Value) Value {
				WSAccept(c)
				tc.fail(c)
				return nil
			})
			conn := wsDial(t, url, nil)
			wsExpectClose(t, conn, websocket.StatusInternalError, "")
			waitDone(t, done)
			out := logs.String()
			if !strings.Contains(out, tc.want) || !strings.Contains(out, `"requestId":"`) {
				t.Errorf("log does not have the error and the request id:\n%s", out)
			}
		})
	}
}

// 21.1: the WebSocket subscriber delivers published values as text
// messages, and the hub can close it (1008 when its queue is full).
func TestWSSubscriber(t *testing.T) {
	streams := make(chan *stream, 1)
	var got Value = "unset"
	url, done := wsServe(t, func(c *Ctx, req Value) Value {
		WSAccept(c)
		streams <- c.currentStream()
		got = WSReceive(c)
		return nil
	})
	conn := wsDial(t, url, nil)
	s := <-streams
	if s.Sub == nil {
		t.Fatal("WSACCEPT did not set the stream's subscriber")
	}
	if !s.Sub.deliver("news", MapOf("headline", "BOO", "n", int64(1)), "message") {
		t.Fatal("deliver returned false on an empty queue")
	}
	s.Sub.deliver("news", "plain text", "ignored")
	if m := wsRead(t, conn); m != `{"headline":"BOO","n":1}` {
		t.Errorf("got %s", m)
	}
	if m := wsRead(t, conn); m != "plain text" {
		t.Errorf("got %s", m)
	}
	s.Sub.close(1008, "TOO SLOW")
	wsExpectClose(t, conn, websocket.StatusPolicyViolation, "TOO SLOW")
	waitDone(t, done)
	if got != nil {
		t.Errorf("WSRECEIVE = %v, want NIL", got)
	}
	if !s.Sub.deliver("news", "after", "") {
		t.Error("deliver to a closed connection asked the hub to evict it again")
	}
}

func TestWSQueueIsBounded(t *testing.T) {
	logs := captureLog(t)
	wc := newWSConn("q", nil, nil) // no goroutines: nothing drains the queue
	for i := range wsQueueSize {
		if !wc.deliver("t", int64(i), "") {
			t.Fatalf("deliver %d returned false", i)
		}
	}
	if wc.deliver("t", "one too many", "") {
		t.Error("deliver past the queue size returned true")
	}
	if wc.send([]byte("x")) {
		t.Error("WSSEND past the queue size returned TRUE")
	}
	if code, _ := wc.closeState(); code != 1008 {
		t.Errorf("a full queue on WSSEND closed with %d, want 1008", code)
	}
	if !strings.Contains(logs.String(), `"level":"WARN"`) {
		t.Errorf("no WARN line: %s", logs.String())
	}
}

// 21.5: shutdown closes with 1001, and a handler blocked in WSRECEIVE returns.
func TestWSShutdown(t *testing.T) {
	streams := make(chan *stream, 1)
	var got Value = "unset"
	url, done := wsServe(t, func(c *Ctx, req Value) Value {
		WSAccept(c)
		streams <- c.currentStream()
		got = WSReceive(c)
		return nil
	})
	conn := wsDial(t, url, nil)
	(<-streams).shutdown()
	wsExpectClose(t, conn, websocket.StatusGoingAway, "SERVER SHUTTING DOWN")
	waitDone(t, done)
	if got != nil {
		t.Errorf("WSRECEIVE = %v, want NIL", got)
	}
}

// 21.4: the per-request built-ins raise ?HTTP ERROR outside a handler, and
// before WSACCEPT or on another kind of stream.
func TestWSOutsideAWebSocket(t *testing.T) {
	bg := NewCtx(nil)
	for name, f := range map[string]func(){
		"WSACCEPT":  func() { WSAccept(bg) },
		"WSRECEIVE": func() { WSReceive(bg) },
		"WSSEND":    func() { WSSend(bg, "x") },
		"WSCLOSE":   func() { WSClose(bg) },
		"WSID":      func() { WSID(bg) },
	} {
		if e := wsRecover(f); e == nil || e.Kind != KindHTTP || !strings.Contains(e.Message, name) {
			t.Errorf("%s outside a handler: got %v", name, e)
		}
	}

	serveOnce(t, httptest.NewRequest("GET", "/s", nil), func(c *Ctx, req Value) Value {
		for name, f := range map[string]func(){
			"WSRECEIVE": func() { WSReceive(c) },
			"WSSEND":    func() { WSSend(c, "x") },
			"WSCLOSE":   func() { WSClose(c) },
			"WSID":      func() { WSID(c) },
		} {
			if e := wsRecover(f); e == nil || e.Kind != KindHTTP || !strings.Contains(e.Message, "WSACCEPT") {
				t.Errorf("%s before WSACCEPT: got %v", name, e)
			}
		}
		c.beginStream("TEST", streamChunked, 200, nil)
		if e := wsRecover(func() { WSAccept(c) }); e == nil || e.Kind != KindHTTP {
			t.Errorf("WSACCEPT on a streamed response: got %v", e)
		}
		return nil
	})
}
