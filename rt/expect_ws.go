package rt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// WebSocket client for rip test (Requirement 21.7, design §4.13):
// WSCONNECT, WSCLIENTSEND, WSCLIENTRECEIVE and WSCLIENTCLOSE.
//
// The first WSCONNECT starts an httptest.Server over the program's own
// App.Handler(), one per App. closeWSTest stops the servers and clients.
// All four raise ?HTTP ERROR outside rip test (testRun()).

// defaultWSReceiveMS is how long WSCLIENTRECEIVE waits when no ms is given.
const defaultWSReceiveMS = 2000

// wsClientReadLimit caps one message the test client accepts.
const wsClientReadLimit = 1 << 20

type wsTestClient struct {
	conn   *websocket.Conn
	msgs   chan string   // text messages, in order; closed when the connection ends
	done   chan struct{} // closed with msgs
	cancel context.CancelFunc
}

var wsTest struct {
	mu      sync.Mutex
	servers map[*App]*httptest.Server
	clients map[string]*wsTestClient
	next    int
}

func requireWSTest(name string) {
	if !testRun() {
		panic(Errorf(KindHTTP, "%s only works under rip test; use it inside a TEST block", name))
	}
}

func wsServer(a *App) *httptest.Server {
	wsTest.mu.Lock()
	defer wsTest.mu.Unlock()
	if s := wsTest.servers[a]; s != nil {
		return s
	}
	if wsTest.servers == nil {
		wsTest.servers = map[*App]*httptest.Server{}
	}
	s := httptest.NewServer(a.Handler())
	wsTest.servers[a] = s
	return s
}

func wsClientFor(name, id string) *wsTestClient {
	wsTest.mu.Lock()
	cl := wsTest.clients[id]
	wsTest.mu.Unlock()
	if cl == nil {
		panic(Errorf(KindHTTP, "%s does not know the client %q; pass the id that WSCONNECT returned, and don't use it after WSCLIENTCLOSE", name, id))
	}
	return cl
}

// closeWSTest closes every test client and stops the servers WSCONNECT
// started. It is safe to call when none were started.
func closeWSTest() {
	wsTest.mu.Lock()
	clients, servers := wsTest.clients, wsTest.servers
	wsTest.clients, wsTest.servers = nil, nil
	wsTest.mu.Unlock()
	for _, cl := range clients {
		_ = cl.conn.Close(websocket.StatusNormalClosure, "")
		cl.cancel()
	}
	for _, s := range servers {
		s.CloseClientConnections()
		s.Close()
	}
}

// WSConnect implements WSCONNECT(path [, headers]) and returns a client id.
func WSConnect(c *Ctx, path string, rest ...Value) string {
	requireWSTest("WSCONNECT")
	if !strings.HasPrefix(path, "/") {
		panic(Errorf(KindTypeMismatch, `WSCONNECT needs a path that starts with /, like WSCONNECT("/chat"); got %q`, path))
	}
	hdr := http.Header{}
	if len(rest) > 0 && rest[0] != nil {
		m, ok := rest[0].(*Map)
		if !ok {
			panic(Errorf(KindTypeMismatch, `WSCONNECT's headers must be a MAP, like {"x-api-key": "secret"}; got %s`, TypeName(rest[0])))
		}
		for _, k := range m.Keys() {
			v, _ := m.Get(k)
			hdr.Set(k, ToString(v))
		}
	}
	if c == nil {
		c = NewCtx(context.Background())
	}
	srv := wsServer(c.App())
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + path

	dctx, dcancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer dcancel()
	conn, resp, err := websocket.Dial(dctx, url, &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		if resp != nil {
			panic(Errorf(KindHTTP, "WSCONNECT %s was refused with status %d; the route must accept the upgrade with WSACCEPT", path, resp.StatusCode))
		}
		panic(Errorf(KindHTTP, "WSCONNECT %s failed: %v", path, err))
	}
	conn.SetReadLimit(wsClientReadLimit)

	rctx, cancel := context.WithCancel(context.Background())
	cl := &wsTestClient{conn: conn, msgs: make(chan string, 1024), done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(cl.done)
		defer close(cl.msgs)
		for {
			_, data, err := conn.Read(rctx)
			if err != nil {
				return
			}
			select {
			case cl.msgs <- string(data):
			case <-rctx.Done():
				return
			}
		}
	}()

	wsTest.mu.Lock()
	if wsTest.clients == nil {
		wsTest.clients = map[string]*wsTestClient{}
	}
	wsTest.next++
	id := "wsc-" + strconv.Itoa(wsTest.next)
	wsTest.clients[id] = cl
	wsTest.mu.Unlock()
	return id
}

// WSClientSend implements WSCLIENTSEND(client, value): a STRING is sent
// as-is, any other value as JSON, as one text message.
func WSClientSend(c *Ctx, client string, v Value) Value {
	requireWSTest("WSCLIENTSEND")
	cl := wsClientFor("WSCLIENTSEND", client)
	var data []byte
	if s, ok := v.(string); ok {
		data = []byte(s)
	} else {
		b, err := marshalValue(v)
		if err != nil {
			panic(Errorf(KindTypeMismatch, "WSCLIENTSEND cannot send this %s as JSON: %v", TypeName(v), err))
		}
		data = b
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cl.conn.Write(ctx, websocket.MessageText, data); err != nil {
		panic(Errorf(KindHTTP, "WSCLIENTSEND failed, the connection is closed: %v", err))
	}
	return nil
}

// WSClientReceive implements WSCLIENTRECEIVE(client [, ms]): the next
// message, or NIL on close or timeout (default 2000 ms).
func WSClientReceive(c *Ctx, client string, rest ...Value) Value {
	requireWSTest("WSCLIENTRECEIVE")
	cl := wsClientFor("WSCLIENTRECEIVE", client)
	ms := int64(defaultWSReceiveMS)
	if len(rest) > 0 && rest[0] != nil {
		n, ok := toInt(rest[0])
		if !ok || n < 0 {
			panic(Errorf(KindTypeMismatch, "WSCLIENTRECEIVE's wait must be a whole number of milliseconds, like WSCLIENTRECEIVE(client, 500); got %s", TypeName(rest[0])))
		}
		ms = n
	}
	t := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer t.Stop()
	select {
	case m, ok := <-cl.msgs:
		if !ok {
			return nil
		}
		return m
	case <-t.C:
		return nil
	}
}

// WSClientClose implements WSCLIENTCLOSE(client).
func WSClientClose(c *Ctx, client string) Value {
	requireWSTest("WSCLIENTCLOSE")
	cl := wsClientFor("WSCLIENTCLOSE", client)
	wsTest.mu.Lock()
	delete(wsTest.clients, client)
	wsTest.mu.Unlock()
	_ = cl.conn.Close(websocket.StatusNormalClosure, "")
	cl.cancel()
	<-cl.done
	return nil
}
