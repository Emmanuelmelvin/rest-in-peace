package rt

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
)

// WebSockets (Requirement 20, design §4.13): WSACCEPT, WSRECEIVE, WSSEND,
// WSCLOSE, WSID, the per-connection writer, the ping loop and the WebSocket
// subscriber for topics.
//
// Owned by task 11.1 (docs/phase9-11-tracks.md, track K). WSAccept checks
// the upgrade and the origin (wsAcceptOptions in ws_policy.go) before
// c.beginStream("WSACCEPT", streamWS, 101, nil), so a rejection can still
// RESPOND; then websocket.Accept(c.w, c.r, opts) takes the connection over.
//
// Each connection runs three goroutines:
//   - the reader, the only caller of conn.Read. It hands text messages to
//     WSRECEIVE through a small inbox, and closes with 1003 on a binary
//     message. The library closes with 1009 when a message is over the cap.
//     Reading all the time also lets the library answer pongs for Ping.
//   - the writer, the only goroutine that sends messages. WSSEND and PUBLISH
//     put messages on its bounded queue (wsQueueSize), so sends never
//     interleave and never block. It also sends the close frame, after
//     sending what is already queued.
//   - the pinger, which pings every interval and drops the connection when a
//     pong doesn't come back within the timeout (wsKeepalive).

const (
	// wsQueueSize is each connection's send queue (Requirement 21.1).
	wsQueueSize = 256
	// wsInboxSize is how many received messages wait for WSRECEIVE before
	// the reader stops reading.
	wsInboxSize = 8
	// wsMaxReason is the longest close reason a close frame can carry.
	wsMaxReason = 123
	// wsGone is the close code for a connection that is already gone: there
	// is no close frame to send.
	wsGone = -1
)

// wsKeepaliveTimes is wsKeepalive, as a variable so tests can shorten it.
var wsKeepaliveTimes = wsKeepalive

// wsConns finds a connection by id for WSSEND(value, connId).
var wsConns = struct {
	sync.RWMutex
	m map[string]*wsConn
}{m: map[string]*wsConn{}}

// wsConn is one accepted WebSocket. It is the stream's State and Sub.
type wsConn struct {
	id   string
	conn *websocket.Conn
	s    *stream

	out chan []byte // send queue, drained by the writer
	in  chan string // received messages; closed when the reader stops

	mu       sync.Mutex
	closing  bool
	code     int // close code, or wsGone
	reason   string
	drain    bool          // send what is queued before the close frame
	closeReq chan struct{} // closed by closeWith

	done chan struct{} // closed once the writer has closed the connection
}

func newWSConn(id string, conn *websocket.Conn, s *stream) *wsConn {
	return &wsConn{
		id:       id,
		conn:     conn,
		s:        s,
		out:      make(chan []byte, wsQueueSize),
		in:       make(chan string, wsInboxSize),
		closeReq: make(chan struct{}),
		done:     make(chan struct{}),
	}
}

// closeWith asks the writer to close the connection. The first call wins;
// it reports whether this call was the first.
func (w *wsConn) closeWith(code int, reason string, drain bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closing {
		return false
	}
	w.closing, w.code, w.reason, w.drain = true, code, reason, drain
	close(w.closeReq)
	return true
}

// closeState is the close code and reason, once closing has started.
func (w *wsConn) closeState() (code int, reason string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.code, w.reason
}

// closedHere reports whether this side started the close (WSCLOSE, an
// error, the hub or shutdown), as opposed to the client going away.
func (w *wsConn) closedHere() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closing && w.code != wsGone
}

// enqueue puts b on the send queue without blocking. full is true when the
// queue had no room; ok is false when the connection is closing or full.
func (w *wsConn) enqueue(b []byte) (ok, full bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closing {
		return false, false
	}
	select {
	case w.out <- b:
		return true, false
	default:
		return false, true
	}
}

// send is WSSEND: a full queue disconnects the connection with 1008, as the
// hub does for PUBLISH (Requirement 21.1).
func (w *wsConn) send(b []byte) bool {
	ok, full := w.enqueue(b)
	if full {
		Log(nil, "WARN", "WEBSOCKET SEND QUEUE IS FULL; CLOSING THE CONNECTION", MapOf("connId", w.id, "code", int64(1008)))
		w.closeWith(1008, "SEND QUEUE IS FULL", false)
	}
	return ok
}

// deliver implements subscriber. It returns false only when the queue is
// full, so the hub evicts slow connections and not ones already closing.
func (w *wsConn) deliver(topic string, v Value, event string) bool {
	_, full := w.enqueue(wsEncode(v))
	return !full
}

// close implements subscriber: the hub (1008) and shutdown (1001) call it.
func (w *wsConn) close(code int, reason string) {
	w.closeWith(code, wsTrimReason(reason), code != 1008)
}

// start runs the reader, writer and pinger.
func (w *wsConn) start() {
	interval, timeout := wsKeepaliveTimes()
	go w.read()
	go w.write(timeout)
	go w.ping(interval, timeout)
}

func (w *wsConn) read() {
	defer func() {
		close(w.in)
		if w.closeWith(wsGone, "", false) {
			w.s.cancel() // the client went away first (CONNECTED() is FALSE)
		}
	}()
	for {
		typ, b, err := w.conn.Read(context.Background())
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			w.closeWith(int(websocket.StatusUnsupportedData), "ONLY TEXT MESSAGES ARE ACCEPTED", false)
			return
		}
		w.s.CountMessage()
		select {
		case w.in <- string(b):
		case <-w.closeReq:
			return
		}
	}
}

func (w *wsConn) write(timeout time.Duration) {
	defer close(w.done)
	send := func(b []byte) bool {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := w.conn.Write(ctx, websocket.MessageText, b); err != nil {
			w.closeWith(wsGone, "", false)
			return false
		}
		w.s.CountMessage()
		return true
	}
loop:
	for {
		select {
		case b := <-w.out:
			if !send(b) {
				break loop
			}
		case <-w.closeReq:
			break loop
		case <-w.s.ctx.Done():
			// The stream ended without closing the connection first.
			w.closeWith(1001, "SERVER SHUTTING DOWN", true)
			break loop
		}
	}

	w.mu.Lock()
	code, reason, drain := w.code, w.reason, w.drain
	w.mu.Unlock()
	if code == wsGone {
		_ = w.conn.CloseNow()
		return
	}
	if drain {
		deadline := time.Now().Add(timeout)
	drained:
		for time.Now().Before(deadline) {
			select {
			case b := <-w.out:
				if !send(b) {
					_ = w.conn.CloseNow()
					return
				}
			default:
				break drained
			}
		}
	}
	_ = w.conn.Close(websocket.StatusCode(code), reason)
}

func (w *wsConn) ping(interval, timeout time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-w.closeReq:
			return
		case <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			err := w.conn.Ping(ctx)
			cancel()
			if err != nil {
				// No pong in time: the client is not answering, so there is
				// no point waiting for a close handshake.
				w.closeWith(wsGone, "", false)
				_ = w.conn.CloseNow()
				return
			}
		}
	}
}

// wsEncode is a message's text: a STRING as-is, any other value as JSON.
func wsEncode(v Value) []byte {
	if s, ok := v.(string); ok {
		return []byte(s)
	}
	return []byte(JSONStringify(v))
}

// wsTrimReason cuts a close reason to what fits in a close frame, on a
// character boundary.
func wsTrimReason(reason string) string {
	if len(reason) <= wsMaxReason {
		return reason
	}
	cut := wsMaxReason
	for cut > 0 && !utf8.RuneStart(reason[cut]) {
		cut--
	}
	return reason[:cut]
}

// wsValidCode reports whether a handler may close with code (RFC 6455
// §7.4): the standard codes an endpoint may send, or an application code.
func wsValidCode(code int64) bool {
	switch {
	case code >= 1000 && code <= 1003, code >= 1007 && code <= 1011:
		return true
	case code >= 3000 && code <= 4999:
		return true
	}
	return false
}

// isWSUpgrade reports whether r asks for a WebSocket.
func isWSUpgrade(r *http.Request) bool {
	return r.Method == http.MethodGet &&
		headerHasToken(r.Header, "Connection", "upgrade") &&
		headerHasToken(r.Header, "Upgrade", "websocket")
}

func headerHasToken(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

// currentWS is the request's WebSocket, or ?HTTP ERROR when there is none.
func currentWS(c *Ctx, name string) *wsConn {
	c.requireHandler(name)
	if s := c.currentStream(); s != nil && s.kind == streamWS {
		if w, ok := s.State.(*wsConn); ok {
			return w
		}
	}
	panic(Errorf(KindHTTP, "%s needs a WebSocket — call WSACCEPT() first in this ROUTE handler", name))
}

// WSAccept implements WSACCEPT([options]) and returns the connection id
// (Requirement 20.1).
func WSAccept(c *Ctx, opts ...Value) string {
	c.requireHandler("WSACCEPT")
	if c.currentStream() != nil {
		// Raises ?HTTP ERROR if the response streams another way.
		s := c.beginStream("WSACCEPT", streamWS, 101, nil)
		if w, ok := s.State.(*wsConn); ok {
			return w.id
		}
	}
	if !isWSUpgrade(c.r) {
		RespondNow(c, http.StatusUpgradeRequired, MapOf("error", "EXPECTED A WEBSOCKET UPGRADE"))
	}
	var o Value
	if len(opts) > 0 {
		o = opts[0]
	}
	accept, err := wsAcceptOptions(c.r, o)
	if err != nil {
		RespondNow(c, http.StatusForbidden, MapOf("error", "ORIGIN NOT ALLOWED"))
	}

	s := c.beginStream("WSACCEPT", streamWS, http.StatusSwitchingProtocols, nil)
	h := c.w.Header()
	for _, k := range c.respOrder { // middleware headers, as on any response
		h.Set(k, c.respHeaders[k])
	}
	conn, err := websocket.Accept(c.w, c.r, accept)
	if err != nil {
		// The library has already answered (for example 403 for an origin
		// it refused), so end the handler quietly.
		Log(c, "WARN", "WEBSOCKET UPGRADE FAILED", MapOf("error", err.Error()))
		End()
	}
	conn.SetReadLimit(wsMaxMessageBytes())

	w := newWSConn(UUID(), conn, s)
	wsConns.Lock()
	wsConns.m[w.id] = w
	wsConns.Unlock()
	s.State = w
	s.attach(w) // after the handshake: if shutdown already ran, this closes it with 1001
	s.OnEnd(func() {
		w.closeWith(int(websocket.StatusNormalClosure), "", true)
		<-w.done
		wsConns.Lock()
		delete(wsConns.m, w.id)
		wsConns.Unlock()
	})
	w.start()
	return w.id
}

// WSReceive implements WSRECEIVE(): the next text message, or NIL once the
// connection has closed (Requirement 20.2).
func WSReceive(c *Ctx) Value {
	w := currentWS(c, "WSRECEIVE")
	if w.closedHere() {
		return nil // drop what is left unread; messages that came before the client closed are still returned
	}
	// Prefer the inbox: when the client goes away, the reader closes it and
	// then cancels the stream's context, so both may be ready at once.
	select {
	case m, ok := <-w.in:
		return wsInboxValue(m, ok)
	default:
	}
	select {
	case m, ok := <-w.in:
		return wsInboxValue(m, ok)
	case <-c.Context().Done():
		select {
		case m, ok := <-w.in:
			return wsInboxValue(m, ok)
		default:
			return nil
		}
	}
}

func wsInboxValue(m string, ok bool) Value {
	if !ok {
		return nil
	}
	return m
}

// WSSend implements WSSEND(value [, connId]) (Requirement 20.3). With a
// connId it works anywhere, so only the form without one needs a handler.
func WSSend(c *Ctx, v Value, rest ...Value) bool {
	if len(rest) == 0 {
		return currentWS(c, "WSSEND").send(wsEncode(v))
	}
	id, _ := rest[0].(string)
	wsConns.RLock()
	w := wsConns.m[id]
	wsConns.RUnlock()
	if w == nil {
		return false
	}
	return w.send(wsEncode(v))
}

// WSClose implements WSCLOSE([code [, reason]]) (Requirement 20.4).
func WSClose(c *Ctx, rest ...Value) Value {
	w := currentWS(c, "WSCLOSE")
	code := int64(websocket.StatusNormalClosure)
	if len(rest) > 0 && rest[0] != nil {
		n, ok := toInt(rest[0])
		if !ok || !wsValidCode(n) {
			panic(Errorf(KindTypeMismatch, "WSCLOSE needs a close code of 1000–1003, 1007–1011 or 3000–4999, got %s %s", TypeName(rest[0]), ToString(rest[0])))
		}
		code = n
	}
	reason := ""
	if len(rest) > 1 && rest[1] != nil {
		reason = wsTrimReason(ToString(rest[1]))
	}
	w.closeWith(int(code), reason, true)
	return nil
}

// WSID implements WSID(): the current connection's id (Requirement 20.4).
func WSID(c *Ctx) string {
	return currentWS(c, "WSID").id
}

// wsCloseError closes the connection with 1011 and no details when the
// handler fails after WSACCEPT (Requirement 20.7). finishStream calls it.
// The error itself has already been logged with the request id.
func wsCloseError(c *Ctx, s *stream) {
	w, ok := s.State.(*wsConn)
	if !ok {
		return
	}
	if w.closeWith(int(websocket.StatusInternalError), "", true) {
		Log(c, "ERROR", "WEBSOCKET CLOSED AFTER AN ERROR", MapOf("connId", w.id, "code", int64(1011)))
	}
}
