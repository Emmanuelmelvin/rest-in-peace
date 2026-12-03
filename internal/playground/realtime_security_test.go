package playground

// Adversarial tests for streams in the hosted playground (task 11.5, track
// O; Requirement 21.6). They build real programs with the Go toolchain, like
// TestEndToEnd, so they are skipped with -short, and they turn green once the
// playground host (9.4), SSE (9.1), hub (9.2) and WebSocket (11.1) tracks
// have merged.
//
// Every helper here starts with t115security.

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const t115securityProgram = `ROUTE GET "/long" CALL Long
ROUTE GET "/hold" CALL Hold
ROUTE GET "/slowfirst" CALL SlowFirst
ROUTE GET "/ws" CALL Sock
SERVE

FUNCTION Long(req)
  SSESTART()
  FOR i = 1 TO 6200
    SLEEP(1)
  NEXT
  SSESEND("done")
END FUNCTION

FUNCTION Hold(req)
  SSESTART()
  SSEHOLD()
END FUNCTION

FUNCTION SlowFirst(req)
  SSESEND("first")
  SLEEP(3000)
  SSESEND("second")
END FUNCTION

FUNCTION Sock(req)
  WSACCEPT()
  WSRECEIVE()
END FUNCTION
`

// t115securityHost starts a playground host with real builds and a 1 s
// request limit, so the host watchdog fires at 2 s.
func t115securityHost(t *testing.T) (*testHost, createResponse) {
	t.Helper()
	if testing.Short() {
		t.Skip("builds real programs; skipped with -short")
	}
	limits := DefaultLimits()
	limits.RequestTimeout = time.Second
	pg := New(Config{DataDir: t.TempDir(), Limits: limits})
	web := httptest.NewServer(pg.Handler())
	t.Cleanup(func() {
		web.Close()
		pg.Close()
	})
	h := &testHost{t: t, pg: pg, web: web}
	return h, h.mustCreate(t115securityProgram)
}

// A stream outlives the 5 s request limit, the host's watchdog and the loop
// guard (21.6): it may stay open up to 60 s.
func TestT115securityStreamOutlivesTheRequestLimit(t *testing.T) {
	h, out := t115securityHost(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, h.web.URL+out.URL+"long", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (not the 508 of a trapped loop): %s", res.StatusCode, body)
	}
	if err != nil || !strings.Contains(string(body), "done") {
		t.Fatalf("the stream was cut off before it finished: %q, %v", body, err)
	}
	h.waitForLog(out.ID, "STREAM CLOSED")
}

// The proxy must not buffer a stream: the first event arrives long before
// the second is sent.
func TestT115securityProxyDoesNotBufferStreams(t *testing.T) {
	h, out := t115securityHost(t)

	res, err := http.Get(h.web.URL + out.URL + "slowfirst")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Fatal("the stream ended without a first event")
			}
			if strings.Contains(l, "first") {
				return
			}
		case <-deadline:
			t.Fatal("the first event did not arrive within 2 s: the proxy is buffering the stream")
		}
	}
}

// At most 5 streams per program (21.6), and the host watchdog leaves idle
// open streams alone.
func TestT115securityPlaygroundAllowsFiveStreams(t *testing.T) {
	h, out := t115securityHost(t)

	var open []*http.Response
	for i := 0; i < 5; i++ {
		res, err := http.Get(h.web.URL + out.URL + "hold")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("stream %d got %d, want 200", i+1, res.StatusCode)
		}
		open = append(open, res)
	}
	// Longer than the request limit plus the watchdog grace.
	time.Sleep(3 * time.Second)

	status, _, body := h.get(out.URL + "hold")
	if status != http.StatusServiceUnavailable || !strings.Contains(body, "TOO MANY OPEN STREAMS") {
		t.Fatalf("sixth stream: %d %q, want 503 TOO MANY OPEN STREAMS (the first five must still be open)", status, body)
	}

	// Closing one makes room again.
	open[0].Body.Close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		res, err := http.Get(h.web.URL + out.URL + "hold")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("a closed stream never gave its slot back")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// The host passes WebSocket upgrades through, and the program's origin check
// still applies behind the proxy: a cross-site page cannot hijack the socket.
func TestT115securityProxyPassesWebSocketsAndKeepsOriginCheck(t *testing.T) {
	h, out := t115securityHost(t)
	wsURL := "ws" + strings.TrimPrefix(h.web.URL, "http") + out.URL + "ws"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("a WebSocket upgrade through the proxy failed: %v", err)
	}
	conn.CloseNow()

	hdr := http.Header{"Origin": []string{"https://evil.example"}}
	conn, res, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: hdr})
	if err == nil {
		conn.CloseNow()
		t.Fatal("a cross-site WebSocket upgrade was accepted through the proxy")
	}
	if res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("got %v, want 403", res)
	}
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(b), "ORIGIN NOT ALLOWED") {
		t.Errorf("body = %q, want ORIGIN NOT ALLOWED", b)
	}
}
