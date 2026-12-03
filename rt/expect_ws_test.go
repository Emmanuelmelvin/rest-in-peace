package rt

import (
	"context"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

// WSConnect and friends (Requirement 21.7, task 11.2). WSACCEPT is task
// 11.1's, so these tests serve with a plain coder/websocket echo handler.

func wsTestMode(t *testing.T) {
	t.Helper()
	testState.mu.Lock()
	old := testState.enabled
	testState.enabled = true
	testState.mu.Unlock()
	t.Cleanup(func() {
		closeWSTest()
		testState.mu.Lock()
		testState.enabled = old
		testState.mu.Unlock()
	})
}

// wsEchoApp has /echo (echoes text with "echo:" prefix, closes on "bye"),
// /hdr (sends back the x-key header) and /plain (not a WebSocket route).
func wsEchoApp() *App {
	a := NewApp("main.bas")
	a.Route("GET", "/echo", func(c *Ctx, req Value) Value {
		conn, err := websocket.Accept(c.w, c.r, nil)
		if err != nil {
			return nil
		}
		defer conn.CloseNow()
		for {
			typ, data, err := conn.Read(context.Background())
			if err != nil {
				return nil
			}
			if string(data) == "bye" {
				conn.Close(websocket.StatusNormalClosure, "")
				return nil
			}
			if conn.Write(context.Background(), typ, append([]byte("echo:"), data...)) != nil {
				return nil
			}
		}
	})
	a.Route("GET", "/hdr", func(c *Ctx, req Value) Value {
		conn, err := websocket.Accept(c.w, c.r, nil)
		if err != nil {
			return nil
		}
		conn.Write(context.Background(), websocket.MessageText, []byte(c.r.Header.Get("X-Key")))
		conn.Close(websocket.StatusNormalClosure, "")
		return nil
	})
	return a
}

func wsTestCtx(a *App) *Ctx {
	c := NewCtx(context.Background())
	c.app = a
	return c
}

func TestWSTestRoundTrip(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	id := WSConnect(c, "/echo")
	if id == "" {
		t.Fatal("empty client id")
	}
	WSClientSend(c, id, "hi")
	if got := WSClientReceive(c, id); got != "echo:hi" {
		t.Fatalf("got %v", got)
	}
}

func TestWSTestSendsNonStringsAsJSON(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	id := WSConnect(c, "/echo")
	WSClientSend(c, id, MapOf("a", int64(1)))
	if got := WSClientReceive(c, id); got != `echo:{"a":1}` {
		t.Fatalf("got %v", got)
	}
}

func TestWSTestMessagesArriveInOrder(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	id := WSConnect(c, "/echo")
	for _, s := range []string{"1", "2", "3"} {
		WSClientSend(c, id, s)
	}
	for _, s := range []string{"1", "2", "3"} {
		if got := WSClientReceive(c, id); got != "echo:"+s {
			t.Fatalf("got %v want %s", got, s)
		}
	}
}

func TestWSTestReceiveTimesOutWithNil(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	id := WSConnect(c, "/echo")
	if got := WSClientReceive(c, id, int64(50)); got != nil {
		t.Fatalf("got %v, want NIL", got)
	}
}

func TestWSTestReceiveNilAfterServerClose(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	id := WSConnect(c, "/echo")
	WSClientSend(c, id, "bye")
	if got := WSClientReceive(c, id); got != nil {
		t.Fatalf("got %v, want NIL", got)
	}
}

func TestWSTestSendsHeaders(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	id := WSConnect(c, "/hdr", MapOf("x-key", "secret"))
	if got := WSClientReceive(c, id); got != "secret" {
		t.Fatalf("got %v", got)
	}
}

func TestWSTestClientCloseThenUseRaises(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	id := WSConnect(c, "/echo")
	if WSClientClose(c, id) != nil {
		t.Fatal("close returns NIL")
	}
	e, _ := escaped(func() { WSClientSend(c, id, "x") }).(*Error)
	if e == nil || e.Kind != KindHTTP {
		t.Fatalf("got %v", e)
	}
}

func TestWSTestRefusedUpgradeRaises(t *testing.T) {
	wsTestMode(t)
	a := wsEchoApp()
	a.Route("GET", "/plain", func(c *Ctx, req Value) Value { return nil })
	c := wsTestCtx(a)
	e, _ := escaped(func() { WSConnect(c, "/plain") }).(*Error)
	if e == nil || e.Kind != KindHTTP || !strings.Contains(e.Message, "WSACCEPT") {
		t.Fatalf("got %v", e)
	}
}

func TestWSTestOutsideTestsRaises(t *testing.T) {
	c := wsTestCtx(wsEchoApp())
	calls := map[string]func(){
		"WSCONNECT":       func() { WSConnect(c, "/echo") },
		"WSCLIENTSEND":    func() { WSClientSend(c, "x", "a") },
		"WSCLIENTRECEIVE": func() { WSClientReceive(c, "x") },
		"WSCLIENTCLOSE":   func() { WSClientClose(c, "x") },
	}
	for name, f := range calls {
		e, _ := escaped(f).(*Error)
		if e == nil || e.Kind != KindHTTP || !strings.Contains(e.Message, name) {
			t.Errorf("%s: got %v", name, e)
		}
	}
}

func TestWSTestBadArguments(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	for name, f := range map[string]func(){
		"path":    func() { WSConnect(c, "echo") },
		"headers": func() { WSConnect(c, "/echo", "nope") },
		"unknown": func() { WSClientReceive(c, "wsc-999") },
	} {
		if _, ok := escaped(f).(*Error); !ok {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestWSTestServerIsSharedPerApp(t *testing.T) {
	wsTestMode(t)
	c := wsTestCtx(wsEchoApp())
	a, b := WSConnect(c, "/echo"), WSConnect(c, "/echo")
	if a == b {
		t.Fatal("ids must differ")
	}
	wsTest.mu.Lock()
	n := len(wsTest.servers)
	wsTest.mu.Unlock()
	if n != 1 {
		t.Fatalf("%d servers", n)
	}
}
