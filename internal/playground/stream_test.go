package playground

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Requirement 21.6, host side: the proxy passes streams through unbuffered,
// gives them a 60 s context instead of the request watchdog, passes WebSocket
// upgrades through, and logs STREAM OPEN and STREAM CLOSED.
//
// These tests point a sandbox at an in-process backend, so each test can
// choose exactly how the "program" streams.

// streamHost is a playground host with one running program whose process is
// the handler h.
func streamHost(t *testing.T, requestTimeout time.Duration, h http.Handler) (*testHost, string) {
	t.Helper()
	host := newTestHost(t, func(l *Limits) { l.RequestTimeout = requestTimeout })
	backend := httptest.NewServer(h)
	t.Cleanup(backend.Close)
	_, portText, _ := net.SplitHostPort(backend.Listener.Addr().String())
	var port int
	fmt.Sscan(portText, &port)

	const id = "00000000000000aa"
	sb := newSandbox(id, "", t.TempDir(), time.Now(), host.pg.cfg.Limits)
	sb.port, sb.state, sb.cmd = port, stateRunning, &exec.Cmd{}
	sb.exited = make(chan struct{})
	close(sb.exited) // so a watchdog restart does not wait for it
	host.pg.mu.Lock()
	host.pg.programs[id] = sb
	host.pg.mu.Unlock()
	t.Cleanup(func() { // there is no real process to stop
		sb.mu.Lock()
		sb.cmd = nil
		sb.mu.Unlock()
	})
	return host, id
}

func shortStreamTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	old := streamTimeout
	streamTimeout = d
	t.Cleanup(func() { streamTimeout = old })
}

// sseBackend sends n events, one every gap, flushing each.
func sseBackend(n int, gap time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for i := range n {
			fmt.Fprintf(w, "data: %d\n\n", i)
			w.(http.Flusher).Flush()
			time.Sleep(gap)
		}
	}
}

func TestStreamSSEIsNotBuffered(t *testing.T) {
	release := make(chan struct{})
	host, id := streamHost(t, 5*time.Second, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		<-release // hold the stream open until the client has seen the event
		fmt.Fprint(w, "data: second\n\n")
	}))
	defer close(release)

	res, err := http.Get(host.web.URL + "/p/" + id + "/live")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(res.Body).ReadString('\n')
		got <- line
	}()
	select {
	case line := <-got:
		if line != "data: first\n" {
			t.Errorf("first line %q", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the first event was held back by the proxy")
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestStreamOutlivesTheRequestWatchdog(t *testing.T) {
	// The request limit is 100 ms (+1 s grace); the stream runs 1.5 s.
	host, id := streamHost(t, 100*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		for i := range 4 {
			fmt.Fprintf(w, "chunk %d\n", i)
			w.(http.Flusher).Flush()
			time.Sleep(375 * time.Millisecond)
		}
	}))
	status, _, body := host.get("/p/" + id + "/export")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %q", status, body)
	}
	if want := "chunk 0\nchunk 1\nchunk 2\nchunk 3\n"; body != want {
		t.Errorf("body %q, want %q", body, want)
	}
	for _, l := range host.pg.lookup(id).logs.snapshot() {
		if strings.Contains(l.Text, "WATCHDOG") {
			t.Errorf("the watchdog fired on a stream: %q", l.Text)
		}
	}
}

func TestStreamDetectedFromAcceptHeader(t *testing.T) {
	// The program sends nothing for 1.5 s: with Accept: text/event-stream the
	// request is a stream from the start, so the request watchdog stays off.
	host, id := streamHost(t, 100*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1500 * time.Millisecond)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: late\n\n")
	}))
	req, _ := http.NewRequest(http.MethodGet, host.web.URL+"/p/"+id+"/live", nil)
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || string(b) != "data: late\n\n" {
		t.Errorf("got %d %q", res.StatusCode, b)
	}
}

func TestStreamEndsAtTheStreamLimit(t *testing.T) {
	shortStreamTimeout(t, 200*time.Millisecond) // + 1 s grace
	host, id := streamHost(t, 5*time.Second, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for {
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	}))
	start := time.Now()
	res, err := http.Get(host.web.URL + "/p/" + id + "/live")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the host never ended a stream past its limit")
	}
	if d := time.Since(start); d < 1200*time.Millisecond {
		t.Errorf("the stream ended after %v, before its limit + grace", d)
	}
}

func TestStreamNonStreamStillTrapped(t *testing.T) {
	// A plain request that hangs still gets the 508 from the watchdog.
	host, id := streamHost(t, 100*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	status, _, body := host.get("/p/" + id + "/hang")
	if status != http.StatusLoopDetected || !strings.Contains(body, "ETERNAL GOTO LOOP") {
		t.Errorf("got %d %q, want 508", status, body)
	}
}

func TestStreamLogsOpenAndClosed(t *testing.T) {
	host, id := streamHost(t, 5*time.Second, sseBackend(3, 10*time.Millisecond))
	status, _, body := host.get("/p/" + id + "/live?x=1")
	if status != http.StatusOK || strings.Count(body, "data: ") != 3 {
		t.Fatalf("got %d %q", status, body)
	}
	lines := host.waitForLog(id, "STREAM OPEN", "STREAM CLOSED")
	var open, closed string
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l.Text, "STREAM OPEN"):
			open = l.Text
		case strings.HasPrefix(l.Text, "STREAM CLOSED"):
			closed = l.Text
		}
	}
	if open != "STREAM OPEN GET /live?x=1 (sse)" {
		t.Errorf("open line %q", open)
	}
	if !regexp.MustCompile(`^STREAM CLOSED \([1-9]\d* messages, \d+ s\)$`).MatchString(closed) {
		t.Errorf("closed line %q", closed)
	}
}

func TestStreamPlainRequestLogsNoStream(t *testing.T) {
	host, id := streamHost(t, 5*time.Second, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"ok": "yes"})
	}))
	if status, _, _ := host.get("/p/" + id + "/plain"); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	host.waitForLog(id, "GET /plain → 200")
	for _, l := range host.pg.lookup(id).logs.snapshot() {
		if strings.HasPrefix(l.Text, "STREAM") {
			t.Errorf("a plain JSON response was logged as a stream: %q", l.Text)
		}
	}
}

func TestStreamWebSocketUpgradePassesThrough(t *testing.T) {
	// A minimal upgrade: the backend answers 101 and then echoes raw bytes.
	// Framing is the program's business; the host only has to pass the
	// upgraded connection through in both directions.
	host, id := streamHost(t, 100*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			http.Error(w, "upgrade header lost", http.StatusBadRequest)
			return
		}
		conn, brw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		fmt.Fprint(brw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		brw.Flush()
		buf := make([]byte, 64)
		for {
			n, err := brw.Read(buf)
			if err != nil {
				return
			}
			conn.Write(buf[:n])
		}
	}))

	conn, err := net.Dial("tcp", host.web.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET /p/%s/ws HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n", id)
	br := bufio.NewReader(conn)
	res, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("status %d %q, want 101", res.StatusCode, b)
	}

	// Past the 100 ms request limit + grace: the upgraded connection lives on.
	time.Sleep(1200 * time.Millisecond)
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprint(conn, "ping")
	got := make([]byte, 4)
	if _, err := io.ReadFull(br, got); err != nil || string(got) != "ping" {
		t.Fatalf("echo %q, %v", got, err)
	}
	conn.Close()
	host.waitForLog(id, "STREAM OPEN GET /ws (websocket)", "STREAM CLOSED", "GET /ws → 101")
}

func TestStreamKindDetection(t *testing.T) {
	req := func(h ...string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for i := 0; i < len(h); i += 2 {
			r.Header.Set(h[i], h[i+1])
		}
		return r
	}
	for _, c := range []struct {
		r    *http.Request
		want string
	}{
		{req(), ""},
		{req("Accept", "application/json"), ""},
		{req("Accept", "text/event-stream"), "sse"},
		{req("Accept", "application/json, Text/Event-Stream;q=0.9"), "sse"},
		{req("Upgrade", "WebSocket", "Connection", "Upgrade"), "websocket"},
		{req("Upgrade", "h2c"), ""},
	} {
		if got := requestStreamKind(c.r); got != c.want {
			t.Errorf("request %v: %q, want %q", c.r.Header, got, c.want)
		}
	}

	resp := func(status int, ct string, length int64, method string) *http.Response {
		h := http.Header{}
		if ct != "" {
			h.Set("Content-Type", ct)
		}
		return &http.Response{StatusCode: status, Header: h, ContentLength: length,
			Request: httptest.NewRequest(method, "/", nil)}
	}
	for _, c := range []struct {
		r    *http.Response
		want string
	}{
		{resp(200, "application/json", 12, "GET"), ""},
		{resp(200, "text/event-stream; charset=utf-8", -1, "GET"), "sse"},
		{resp(200, "application/x-ndjson", -1, "GET"), "chunked"},
		{resp(200, "text/plain", -1, "HEAD"), ""},
		{resp(101, "", 0, "GET"), "websocket"},
	} {
		if got := responseStreamKind(c.r); got != c.want {
			t.Errorf("response %d %q %d %s: %q, want %q", c.r.StatusCode, c.r.Header.Get("Content-Type"),
				c.r.ContentLength, c.r.Request.Method, got, c.want)
		}
	}
}
