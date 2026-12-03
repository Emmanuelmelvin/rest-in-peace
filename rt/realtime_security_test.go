package rt

// Adversarial tests for the realtime features (task 11.5, track O). They are
// written against Requirements 18 to 21 and design §4.13, and turn green as
// the feature tracks (SSE, hub, WebSocket, policy) merge. Until then the
// built-ins panic "not built yet" and these tests fail.
//
// Every helper and type here starts with t115security, so it cannot clash
// with another track's test files in package rt.

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// ---- helpers ---------------------------------------------------------------

// t115securityApp serves an app built by setup on a real HTTP server, and
// ends every open stream before the server closes.
func t115securityApp(t *testing.T, setup func(a *App)) *httptest.Server {
	t.Helper()
	a := NewApp("main.bas")
	setup(a)
	ts := httptest.NewServer(a.Handler())
	t.Cleanup(ts.Close)
	t.Cleanup(a.closeStreams) // runs first, so blocked handlers return
	return ts
}

// t115securityLog collects log lines; unlike captureLog it is safe to read
// while handlers are still logging.
type t115securityLog struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (l *t115securityLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *t115securityLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func t115securityCaptureLog(t *testing.T) *t115securityLog {
	t.Helper()
	l := &t115securityLog{}
	SetLogOutput(l)
	t.Cleanup(func() { SetLogOutput(os.Stdout) })
	return l
}

// t115securityEvents parses an SSE body with the shared parser.
func t115securityEvents(body io.Reader) []sseEvent {
	br := bufio.NewReader(body)
	var out []sseEvent
	last := ""
	for {
		ev, err := readSSE(br, 1<<20, last)
		if err != nil {
			return out
		}
		last = ev.ID
		out = append(out, ev)
	}
}

func t115securityGet(t *testing.T, url string) (int, string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// t115securityEventually polls cond until it holds or d passes.
func t115securityEventually(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s", d, what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func t115securityWSURL(ts *httptest.Server, path string) string {
	return "ws" + strings.TrimPrefix(ts.URL, "http") + path
}

// t115securityEchoWS registers an echoing WebSocket route.
func t115securityEchoWS(a *App, path string, opts ...Value) {
	a.Route("GET", path, func(c *Ctx, req Value) Value {
		WSAccept(c, opts...)
		for {
			m := WSReceive(c)
			if m == nil {
				return nil
			}
			WSSend(c, m)
		}
	})
}

// t115securitySub is a fake subscriber for the hub.
type t115securitySub struct {
	accept    bool // what deliver returns
	attempts  atomic.Int64
	delivered atomic.Int64
	closed    atomic.Int64
	code      atomic.Int64
}

func (s *t115securitySub) deliver(topic string, v Value, event string) bool {
	s.attempts.Add(1)
	if !s.accept {
		return false
	}
	s.delivered.Add(1)
	return true
}

func (s *t115securitySub) close(code int, reason string) {
	s.code.Store(int64(code))
	s.closed.Add(1)
}

// ---- SSE event injection (Requirement 18.1) --------------------------------

func TestT115securitySSEDataCannotInjectEvents(t *testing.T) {
	payloads := []string{
		"a\n\nevent: evil\ndata: injected",
		"a\r\n\r\nevent: evil\r\ndata: injected",
		"a\rid: 99\rb",
		"a\n\n\n\nretry: 1\n",
		"x\u2028event: evil", // not a line break for SSE: must pass through as data
	}
	for i, payload := range payloads {
		payload := payload
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			ts := t115securityApp(t, func(a *App) {
				a.Route("GET", "/s", func(c *Ctx, req Value) Value {
					SSESend(c, payload)
					return nil
				})
			})
			res, err := http.Get(ts.URL + "/s")
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			raw, _ := io.ReadAll(res.Body)
			body := string(raw)

			if got := res.Header.Get("Content-Type"); got != "text/event-stream" {
				t.Errorf("Content-Type = %q", got)
			}
			// No line of the wire format may be a field the caller did not set.
			norm := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(body)
			for _, line := range strings.Split(norm, "\n") {
				for _, f := range []string{"event:", "id:", "retry:"} {
					if strings.HasPrefix(line, f) {
						t.Fatalf("payload injected a %q line into the wire format:\n%q", f, body)
					}
				}
			}
			events := t115securityEvents(strings.NewReader(body))
			if len(events) != 1 {
				t.Fatalf("one SSESEND produced %d events, want 1:\n%q", len(events), body)
			}
			want := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(payload)
			if events[0].Event != "message" || events[0].ID != "" || events[0].Data != want {
				t.Errorf("event = %+v, want a plain message with data %q", events[0], want)
			}
		})
	}
}

func TestT115securitySSEEventAndIDRejectLineBreaks(t *testing.T) {
	cases := []struct{ name, event, id string }{
		{"event LF", "a\nevent: evil", ""},
		{"event CR", "a\rb", ""},
		{"event CRLF", "a\r\nb", ""},
		{"id LF", "ok", "1\ndata: evil"},
		{"id CR", "ok", "1\rdata: evil"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			errs := make(chan *Error, 1)
			ts := t115securityApp(t, func(a *App) {
				a.Route("GET", "/s", func(c *Ctx, req Value) Value {
					func() {
						defer func() {
							if r := recover(); r != nil {
								errs <- FromPanic(r)
							} else {
								errs <- nil
							}
						}()
						SSESend(c, "x", tc.event, tc.id)
					}()
					return nil
				})
			})
			_, body := t115securityGet(t, ts.URL+"/s")
			e := <-errs
			if e == nil || e.Kind != KindTypeMismatch {
				t.Fatalf("got %v, want ?TYPE MISMATCH ERROR", e)
			}
			if strings.Contains(body, "evil") {
				t.Errorf("the rejected value reached the wire: %q", body)
			}
		})
	}
}

// PUBLISH's event name comes from the program too; it must not inject either.
func TestT115securityPublishEventNameCannotInject(t *testing.T) {
	ts := t115securityApp(t, func(a *App) {
		a.Route("GET", "/sub", func(c *Ctx, req Value) Value {
			Subscribe(c, "t115inject")
			SSEHold(c)
			return nil
		})
	})
	res, err := http.Get(ts.URL + "/sub")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	ctx := NewCtx(context.Background())
	t115securityEventually(t, 5*time.Second, "the subscription", func() bool {
		return Publish(ctx, "t115inject", "probe") >= 1
	})

	var got *Error
	func() {
		defer func() {
			if r := recover(); r != nil {
				got = FromPanic(r)
			}
		}()
		Publish(ctx, "t115inject", "x", "a\ndata: evil")
	}()
	if got == nil || got.Kind != KindTypeMismatch {
		t.Errorf("PUBLISH with a CR/LF event name raised %v, want ?TYPE MISMATCH ERROR", got)
	}
}

// ---- errors after the stream started never leak details (21.3, 20.7) -------

func TestT115securityErrorAfterSSEStartLeaksNothing(t *testing.T) {
	t115securityCaptureLog(t)
	ts := t115securityApp(t, func(a *App) {
		a.Route("GET", "/s", func(c *Ctx, req Value) Value {
			SSESend(c, "hello")
			panic(Errorf(KindUser, "SECRET-DB-PASSWORD hunter2"))
		})
	})
	status, body := t115securityGet(t, ts.URL+"/s")
	if status != 200 {
		t.Fatalf("status = %d, want 200 (already sent)", status)
	}
	if strings.Contains(body, "SECRET") || strings.Contains(body, "hunter2") {
		t.Fatalf("error details reached the client: %q", body)
	}
	events := t115securityEvents(strings.NewReader(body))
	if len(events) != 2 || events[0].Data != "hello" || events[1].Event != "error" {
		t.Fatalf("events = %+v, want the message and then event: error", events)
	}
	m, ok := JSONParse(events[1].Data).(*Map)
	if !ok {
		t.Fatalf("error event data is not a JSON object: %q", events[1].Data)
	}
	if e, _ := m.Get("error"); e != "INTERNAL ERROR" {
		t.Errorf("error = %v, want INTERNAL ERROR", e)
	}
	if id, _ := m.Get("requestId"); id == nil || id == "" {
		t.Errorf("error event has no requestId: %q", events[1].Data)
	}
}

func TestT115securityErrorAfterWSAcceptClosesWith1011(t *testing.T) {
	logs := t115securityCaptureLog(t)
	ts := t115securityApp(t, func(a *App) {
		a.Route("GET", "/ws", func(c *Ctx, req Value) Value {
			WSAccept(c)
			panic(Errorf(KindUser, "SECRET-DB-PASSWORD hunter2"))
		})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, t115securityWSURL(ts, "/ws"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	_, _, err = conn.Read(ctx)
	if got := websocket.CloseStatus(err); got != websocket.StatusInternalError {
		t.Fatalf("close status = %d (%v), want 1011", got, err)
	}
	if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("close reason leaks details: %v", err)
	}
	t115securityEventually(t, 2*time.Second, "the error in the log, with its request id", func() bool {
		return strings.Contains(logs.String(), `"requestId"`)
	})
}

// ---- slow subscribers (21.1) ----------------------------------------------

// A subscriber whose queue is full is evicted with a WARN, and never holds
// up PUBLISH for the others.
func TestT115securityFullQueueEvictsOnlyThatSubscriber(t *testing.T) {
	logs := t115securityCaptureLog(t)
	good := &t115securitySub{accept: true}
	full := &t115securitySub{accept: false}

	ts := t115securityApp(t, func(a *App) {
		sub := func(path string, s *t115securitySub) {
			a.Route("GET", path, func(c *Ctx, req Value) Value {
				st := c.beginStream("SSESEND", streamSSE, 200, nil)
				st.Sub = s
				Subscribe(c, "t115evict")
				<-st.Context().Done()
				return nil
			})
		}
		sub("/good", good)
		sub("/full", full)
	})
	for _, p := range []string{"/good", "/full"} {
		res, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
	}

	ctx := NewCtx(context.Background())
	// Publish until the healthy subscriber has received and the full one
	// has been evicted; either may subscribe a moment after the response starts.
	t115securityEventually(t, 5*time.Second, "delivery and eviction", func() bool {
		Publish(ctx, "t115evict", "probe")
		return good.delivered.Load() > 0 && full.closed.Load() > 0
	})

	start := time.Now()
	Publish(ctx, "t115evict", "after")
	if d := time.Since(start); d > time.Second {
		t.Errorf("PUBLISH took %s with a full subscriber", d)
	}
	before := full.attempts.Load()
	Publish(ctx, "t115evict", "again")
	if full.attempts.Load() != before {
		t.Error("an evicted subscriber is still being delivered to")
	}
	if good.delivered.Load() < 3 {
		t.Errorf("the healthy subscriber got %d messages, want every one", good.delivered.Load())
	}
	if !strings.Contains(logs.String(), `"level":"WARN"`) {
		t.Errorf("no WARN line for the eviction; log:\n%s", logs.String())
	}
}

// A real client that never reads must be disconnected without slowing
// PUBLISH, and a healthy client on the same topic keeps receiving.
func TestT115securitySlowSSEClientIsDisconnected(t *testing.T) {
	logs := t115securityCaptureLog(t)
	ts := t115securityApp(t, func(a *App) {
		a.Route("GET", "/sub", func(c *Ctx, req Value) Value {
			Subscribe(c, "t115slow")
			SSEHold(c)
			return nil
		})
	})
	addr := strings.TrimPrefix(ts.URL, "http://")
	slow, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Close()
	if tc, ok := slow.(*net.TCPConn); ok {
		_ = tc.SetReadBuffer(1024)
	}
	fmt.Fprintf(slow, "GET /sub HTTP/1.1\r\nHost: %s\r\n\r\n", addr)

	fast, err := http.Get(ts.URL + "/sub")
	if err != nil {
		t.Fatal(err)
	}
	defer fast.Body.Close()
	var sawMarker atomic.Bool
	go func() {
		br := bufio.NewReader(fast.Body)
		last := ""
		for {
			ev, err := readSSE(br, 1<<20, last)
			if err != nil {
				return
			}
			last = ev.ID
			if ev.Data == "t115-marker" {
				sawMarker.Store(true)
			}
		}
	}()

	ctx := NewCtx(context.Background())
	t115securityEventually(t, 5*time.Second, "both subscriptions", func() bool {
		return Publish(ctx, "t115slow", "probe") >= 2
	})

	big := strings.Repeat("x", 16<<10)
	start := time.Now()
	for i := 0; i < 5000 && !strings.Contains(logs.String(), `"level":"WARN"`); i++ {
		t0 := time.Now()
		Publish(ctx, "t115slow", big)
		if d := time.Since(t0); d > time.Second {
			t.Fatalf("one PUBLISH took %s: a slow client is slowing everyone down", d)
		}
		time.Sleep(time.Millisecond)
	}
	if !strings.Contains(logs.String(), `"level":"WARN"`) {
		t.Fatalf("the client that never reads was not disconnected after %s", time.Since(start))
	}
	Publish(ctx, "t115slow", "t115-marker")
	t115securityEventually(t, 5*time.Second, "the healthy client to get the marker", sawMarker.Load)
}

// A slow reader of a WebSocket topic is closed with 1008.
func TestT115securitySlowWebSocketIsClosedWith1008(t *testing.T) {
	t115securityCaptureLog(t)
	ts := t115securityApp(t, func(a *App) {
		a.Route("GET", "/ws", func(c *Ctx, req Value) Value {
			WSAccept(c)
			Subscribe(c, "t115wsslow")
			for WSReceive(c) != nil {
			}
			return nil
		})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, t115securityWSURL(ts, "/ws"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	// Do not read. Keep publishing until the server gives up on us.
	pc := NewCtx(context.Background())
	t115securityEventually(t, 5*time.Second, "the subscription", func() bool {
		return Publish(pc, "t115wsslow", "probe") >= 1
	})
	big := strings.Repeat("y", 16<<10)
	t115securityEventually(t, 20*time.Second, "the server to evict the reader", func() bool {
		for i := 0; i < 20; i++ {
			if Publish(pc, "t115wsslow", big) == 0 {
				return true
			}
		}
		return false
	})
	// Now read: what was queued comes first, then the close.
	conn.SetReadLimit(1 << 20)
	var last error
	for {
		if _, _, last = conn.Read(ctx); last != nil {
			break
		}
	}
	if got := websocket.CloseStatus(last); got != websocket.StatusPolicyViolation {
		t.Errorf("close status = %d (%v), want 1008", got, last)
	}
}

// ---- slowloris and idle clients --------------------------------------------

// A client that dribbles request headers is cut off by ReadHeaderTimeout,
// and does not stop other requests being served meanwhile.
func TestT115securitySlowlorisIsCutOff(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the 10 s header timeout; skipped with -short")
	}
	a := NewApp("main.bas")
	a.Route("GET", "/s", func(c *Ctx, req Value) Value { return MapOf("ok", true) })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.serveOn(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	addr := ln.Addr().String()

	var conns []net.Conn
	for i := 0; i < 50; i++ {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		fmt.Fprintf(c, "GET /s HTTP/1.1\r\nHost: x\r\nX-Slow: ")
		conns = append(conns, c)
	}
	if status, _ := t115securityGet(t, "http://"+addr+"/s"); status != 200 {
		t.Fatalf("a normal request got %d while 50 clients were dribbling", status)
	}
	// Every dribbling connection must be closed by the server.
	for i, c := range conns {
		_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
		if _, err := io.ReadAll(c); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				t.Fatalf("connection %d was still open after 20 s of dribbling", i)
			}
		}
	}
}

// ---- oversized and binary WebSocket frames (20.5) --------------------------

func TestT115securityWSOversizedMessageClosesWith1009(t *testing.T) {
	ts := t115securityApp(t, func(a *App) { t115securityEchoWS(a, "/ws") })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, t115securityWSURL(ts, "/ws"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)

	// At the cap: accepted and echoed.
	atCap := strings.Repeat("a", 64<<10)
	if err := conn.Write(ctx, websocket.MessageText, []byte(atCap)); err != nil {
		t.Fatal(err)
	}
	if _, b, err := conn.Read(ctx); err != nil || len(b) != len(atCap) {
		t.Fatalf("a message at the cap: %d bytes, %v", len(b), err)
	}
	// One byte over: the connection closes with 1009.
	_ = conn.Write(ctx, websocket.MessageText, []byte(atCap+"b"))
	_, _, err = conn.Read(ctx)
	if got := websocket.CloseStatus(err); got != websocket.StatusMessageTooBig {
		t.Fatalf("close status = %d (%v), want 1009", got, err)
	}
}

func TestT115securityWSMaxMessageBytesEnv(t *testing.T) {
	t.Setenv("RIP_WS_MAX_MESSAGE_BYTES", "100")
	ts := t115securityApp(t, func(a *App) { t115securityEchoWS(a, "/ws") })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, t115securityWSURL(ts, "/ws"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := conn.Write(ctx, websocket.MessageText, []byte(strings.Repeat("a", 100))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("a 100-byte message with a 100-byte cap: %v", err)
	}
	_ = conn.Write(ctx, websocket.MessageText, []byte(strings.Repeat("a", 101)))
	_, _, err = conn.Read(ctx)
	if got := websocket.CloseStatus(err); got != websocket.StatusMessageTooBig {
		t.Fatalf("close status = %d (%v), want 1009", got, err)
	}
}

func TestT115securityWSBinaryMessageClosesWith1003(t *testing.T) {
	ts := t115securityApp(t, func(a *App) { t115securityEchoWS(a, "/ws") })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, payload := range [][]byte{{0x00}, {0xff, 0xfe, 0x00, 0x01}, []byte("looks like text")} {
		conn, _, err := websocket.Dial(ctx, t115securityWSURL(ts, "/ws"), nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Write(ctx, websocket.MessageBinary, payload)
		_, _, err = conn.Read(ctx)
		conn.CloseNow()
		if got := websocket.CloseStatus(err); got != websocket.StatusUnsupportedData {
			t.Errorf("binary %q: close status = %d (%v), want 1003", payload, got, err)
		}
	}
	// The server is still healthy afterwards.
	conn, _, err := websocket.Dial(ctx, t115securityWSURL(ts, "/ws"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := conn.Write(ctx, websocket.MessageText, []byte("hi")); err != nil {
		t.Fatal(err)
	}
	if _, b, err := conn.Read(ctx); err != nil || string(b) != "hi" {
		t.Fatalf("echo after the attacks: %q, %v", b, err)
	}
}

// ---- cross-site WebSocket hijacking (20.1) ---------------------------------

func t115securityDial(ts *httptest.Server, path, origin string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	return websocket.Dial(ctx, t115securityWSURL(ts, path), &websocket.DialOptions{HTTPHeader: h})
}

func t115securityExpectForbidden(t *testing.T, ts *httptest.Server, path, origin string) {
	t.Helper()
	conn, res, err := t115securityDial(ts, path, origin)
	if err == nil {
		conn.CloseNow()
		t.Errorf("Origin %q was accepted on %s", origin, path)
		return
	}
	if res == nil || res.StatusCode != http.StatusForbidden {
		t.Errorf("Origin %q: got %v, want 403", origin, res)
		return
	}
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(b), "ORIGIN NOT ALLOWED") {
		t.Errorf("Origin %q: body %q, want ORIGIN NOT ALLOWED", origin, b)
	}
}

func t115securityExpectAccepted(t *testing.T, ts *httptest.Server, path, origin string) {
	t.Helper()
	conn, res, err := t115securityDial(ts, path, origin)
	if err != nil {
		t.Errorf("Origin %q on %s was refused: %v (%v)", origin, path, err, res)
		return
	}
	conn.CloseNow()
}

func TestT115securityWSDefaultOriginIsSameHostOnly(t *testing.T) {
	ts := t115securityApp(t, func(a *App) { t115securityEchoWS(a, "/ws") })
	host := strings.TrimPrefix(ts.URL, "http://")

	t115securityExpectAccepted(t, ts, "/ws", "")             // not a browser
	t115securityExpectAccepted(t, ts, "/ws", "http://"+host) // same host
	t115securityExpectForbidden(t, ts, "/ws", "https://evil.example")
	t115securityExpectForbidden(t, ts, "/ws", "http://"+host+".evil.example")
	t115securityExpectForbidden(t, ts, "/ws", "http://evil.example/"+host)
	t115securityExpectForbidden(t, ts, "/ws", "null")
}

func TestT115securityWSOriginsOptionIsStrict(t *testing.T) {
	ts := t115securityApp(t, func(a *App) {
		t115securityEchoWS(a, "/ws", MapOf("origins", ArrayOf("https://*.example.com")))
	})
	t115securityExpectAccepted(t, ts, "/ws", "https://app.example.com")
	t115securityExpectForbidden(t, ts, "/ws", "https://evil.com")
	t115securityExpectForbidden(t, ts, "/ws", "https://example.com.evil.com")
	t115securityExpectForbidden(t, ts, "/ws", "https://app.example.com.evil.com")
	t115securityExpectForbidden(t, ts, "/ws", "https://evilexample.com")
}

func TestT115securityWSRequiresUpgrade(t *testing.T) {
	ts := t115securityApp(t, func(a *App) { t115securityEchoWS(a, "/ws") })
	status, body := t115securityGet(t, ts.URL+"/ws")
	if status != http.StatusUpgradeRequired || !strings.Contains(body, "EXPECTED A WEBSOCKET UPGRADE") {
		t.Errorf("got %d %q, want 426 EXPECTED A WEBSOCKET UPGRADE", status, body)
	}
}

// A rejected handshake must not leave a stream slot taken.
func TestT115securityRejectedHandshakesDoNotLeakSlots(t *testing.T) {
	t.Setenv("RIP_MAX_STREAMS", "2")
	ts := t115securityApp(t, func(a *App) { t115securityEchoWS(a, "/ws") })
	for i := 0; i < 10; i++ {
		t115securityExpectForbidden(t, ts, "/ws", "https://evil.example")
		_, _ = t115securityGet(t, ts.URL+"/ws") // 426
	}
	t115securityExpectAccepted(t, ts, "/ws", "")
}

// ---- the stream cap (21.2) -------------------------------------------------

func t115securityHoldRoutes(a *App) {
	a.Route("GET", "/stream", func(c *Ctx, req Value) Value {
		SSEStart(c)
		SSEHold(c)
		return nil
	})
	a.Route("POST", "/stream", func(c *Ctx, req Value) Value {
		SSEStart(c)
		SSEHold(c)
		return nil
	})
	a.Route("GET", "/plain", func(c *Ctx, req Value) Value { return MapOf("ok", true) })
}

func t115securityOpen(t *testing.T, ts *httptest.Server) *http.Response {
	t.Helper()
	res, err := http.Get(ts.URL + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

// t115securityWaitNoStreams waits for streams left by earlier tests to
// release their slots: the stream count is process-wide, and a handler
// returns a little after its test has finished.
func t115securityWaitNoStreams(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		streamSlots.mu.Lock()
		n := streamSlots.open
		streamSlots.mu.Unlock()
		if n == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d streams from earlier tests are still open", n)
		}
	}
}

func t115securityCapScenario(t *testing.T, cap int) {
	t115securityWaitNoStreams(t)
	ts := t115securityApp(t, t115securityHoldRoutes)
	var open []*http.Response
	for i := 0; i < cap; i++ {
		res := t115securityOpen(t, ts)
		if res.StatusCode != 200 {
			t.Fatalf("stream %d of %d got %d", i+1, cap, res.StatusCode)
		}
		open = append(open, res)
	}
	// Every request over the cap is refused, however often it tries.
	for i := 0; i < 20; i++ {
		res, err := http.Get(ts.URL + "/stream")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 503 || !strings.Contains(string(b), "TOO MANY OPEN STREAMS") {
			t.Fatalf("over the cap: %d %q, want 503 TOO MANY OPEN STREAMS", res.StatusCode, b)
		}
	}
	// Ordinary routes are not streams.
	if status, _ := t115securityGet(t, ts.URL+"/plain"); status != 200 {
		t.Errorf("a plain route got %d at the cap", status)
	}
	// Disconnecting frees a slot, and refusals did not use any.
	open[0].Body.Close()
	t115securityEventually(t, 5*time.Second, "a slot to free up", func() bool {
		res, err := http.Get(ts.URL + "/stream")
		if err != nil {
			return false
		}
		t.Cleanup(func() { res.Body.Close() })
		return res.StatusCode == 200
	})
}

func TestT115securityStreamCap(t *testing.T) {
	t.Setenv("RIP_MAX_STREAMS", "3")
	t115securityCapScenario(t, 3)
}

// The cap applies to the request body too (Requirement 21.2): the request
// that opens a stream is refused when its body is too large.
func TestT115securityStreamRouteStillCapsTheBody(t *testing.T) {
	ts := t115securityApp(t, t115securityHoldRoutes)
	body := `{"x": "` + strings.Repeat("a", DefaultMaxBody+10) + `"}`
	res, err := http.Post(ts.URL+"/stream", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("got %d, want 413", res.StatusCode)
	}
}

// ---- shutdown with 500 open streams (21.5) ---------------------------------

func TestT115securityShutdownWith500Streams(t *testing.T) {
	if testing.Short() {
		t.Skip("opens 500 connections; skipped with -short")
	}
	t.Setenv("RIP_MAX_STREAMS", "1000")
	const sseN, wsN = 450, 50

	a := NewApp("main.bas")
	t115securityHoldRoutes(a)
	a.Route("GET", "/ws", func(c *Ctx, req Value) Value {
		WSAccept(c)
		for WSReceive(c) != nil {
		}
		return nil
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- a.serveOn(ctx, ln) }()
	addr := ln.Addr().String()

	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	var sseBad, wsBad, ws1001, sseClean atomic.Int64
	var ended sync.WaitGroup
	sem := make(chan struct{}, 25)
	var opened sync.WaitGroup
	dctx, dcancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer dcancel()

	for i := 0; i < sseN; i++ {
		opened.Add(1)
		ended.Add(1)
		go func() {
			defer ended.Done()
			sem <- struct{}{}
			res, err := client.Get("http://" + addr + "/stream")
			<-sem
			opened.Done()
			if err != nil || res.StatusCode != 200 {
				sseBad.Add(1)
				return
			}
			defer res.Body.Close()
			if _, err := io.Copy(io.Discard, res.Body); err == nil {
				sseClean.Add(1)
			}
		}()
	}
	for i := 0; i < wsN; i++ {
		opened.Add(1)
		ended.Add(1)
		go func() {
			defer ended.Done()
			sem <- struct{}{}
			conn, _, err := websocket.Dial(dctx, "ws://"+addr+"/ws", nil)
			<-sem
			opened.Done()
			if err != nil {
				wsBad.Add(1)
				return
			}
			defer conn.CloseNow()
			for {
				if _, _, err := conn.Read(dctx); err != nil {
					if websocket.CloseStatus(err) == websocket.StatusGoingAway {
						ws1001.Add(1)
					}
					return
				}
			}
		}()
	}
	opened.Wait()
	if sseBad.Load() != 0 || wsBad.Load() != 0 {
		t.Fatalf("%d SSE and %d WebSocket clients failed to connect", sseBad.Load(), wsBad.Load())
	}

	start := time.Now()
	cancel() // SIGTERM
	select {
	case err := <-served:
		if err != nil {
			t.Errorf("serveOn returned %v", err)
		}
	case <-time.After(ShutdownTimeout):
		t.Fatalf("shutdown did not finish within the %s shutdown timeout", ShutdownTimeout)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("shutdown took %s with %d streams open; blocked handlers must return at once", d, sseN+wsN)
	}

	finished := make(chan struct{})
	go func() { ended.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("some clients were never disconnected")
	}
	if got := sseClean.Load(); got != sseN {
		t.Errorf("%d of %d SSE streams ended cleanly", got, sseN)
	}
	if got := ws1001.Load(); got != wsN {
		t.Errorf("%d of %d WebSockets closed with 1001", got, wsN)
	}
}

// After shutdown starts, no new stream may open.
func TestT115securityNoNewStreamsDuringShutdown(t *testing.T) {
	a := NewApp("main.bas")
	t115securityHoldRoutes(a)
	ts := httptest.NewServer(a.Handler())
	defer ts.Close()

	res := t115securityOpen(t, ts)
	if res.StatusCode != 200 {
		t.Fatalf("got %d", res.StatusCode)
	}
	a.closeStreams()
	done := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, res.Body); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the open stream was not ended by closeStreams")
	}
	// A request that sneaks in after closeStreams must not hang the server:
	// either it is refused, or its stream is ended at once.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/stream", nil)
	late, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	defer late.Body.Close()
	if _, err := io.Copy(io.Discard, late.Body); err != nil && ctx.Err() != nil {
		t.Error("a stream opened after shutdown started was never ended")
	}
}

// ---- playground limits inside rt (21.6) ------------------------------------

func TestT115securityPlaygroundStreamDeadlineAndLimit(t *testing.T) {
	t.Setenv("RIP_PLAYGROUND", "1")
	if got := playgroundStreamLimit(); got != 5 {
		t.Errorf("playgroundStreamLimit() = %d, want 5", got)
	}

	type window struct{ before, after time.Duration }
	got := make(chan window, 1)
	ts := t115securityApp(t, func(a *App) {
		a.Route("GET", "/s", func(c *Ctx, req Value) Value {
			w := window{before: time.Until(c.deadline)}
			SSEStart(c)
			w.after = time.Until(c.deadline)
			got <- w
			return nil
		})
		t115securityHoldRoutes(a)
	})
	t115securityGet(t, ts.URL+"/s")
	w := <-got
	if w.before < 3*time.Second || w.before > PlaygroundRequestTimeout+time.Second {
		t.Errorf("the deadline before the stream is %s away, want about 5 s", w.before)
	}
	if w.after < 55*time.Second || w.after > 61*time.Second {
		t.Errorf("the deadline after the stream starts is %s away, want about 60 s", w.after)
	}

	// The sixth open stream is refused.
	t115securityCapScenario(t, 5)
}

func TestT115securityNoPlaygroundLimitOutsidePlayground(t *testing.T) {
	t.Setenv("RIP_PLAYGROUND", "")
	if got := playgroundStreamLimit(); got != 0 {
		t.Errorf("playgroundStreamLimit() = %d outside the playground, want 0", got)
	}
}
