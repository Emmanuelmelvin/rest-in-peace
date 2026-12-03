package rt

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Streaming & realtime (Requirements 18–21, design §4.13). This file is the
// shared core that task 9.0 wrote in full: the stream state machine that
// SSE (sse.go), streamed responses (stream.go) and WebSockets (ws.go) all
// sit on, plus CONNECTED. The per-feature files fill in the built-ins.
//
// A request's response is either an ordinary one (written by writeResponse
// when the handler ends) or a stream. A stream starts when a built-in calls
// c.beginStream: from then on the status and headers are on the wire, RESPOND
// can no longer change them, and serveRequest hands the end of the request to
// c.finishStream instead of writeResponse.

// streamKind is what a response streams as. One response streams as one kind
// only (Requirement 19.4).
type streamKind uint8

const (
	streamSSE     streamKind = iota + 1 // text/event-stream (sse.go)
	streamChunked                       // STREAMSTART/STREAMWRITE/STREAMLINE (stream.go)
	streamWS                            // WebSocket (ws.go)
)

func (k streamKind) String() string {
	switch k {
	case streamSSE:
		return "SSE"
	case streamChunked:
		return "STREAM"
	case streamWS:
		return "WEBSOCKET"
	}
	return "UNKNOWN"
}

// subscriber is a connection that PUBLISH can deliver to (Requirement 21.1).
// sse.go and ws.go implement it with their own bounded queue and writer
// goroutine, so deliver never blocks.
type subscriber interface {
	// deliver queues one published value. It returns false when the queue
	// is full; the hub then closes the subscriber.
	deliver(topic string, v Value, event string) bool
	// close ends the connection: WebSockets send the close code and reason,
	// and SSE streams just end.
	close(code int, reason string)
}

// stream is one open SSE stream, streamed response or WebSocket.
type stream struct {
	kind    streamKind
	status  int
	started time.Time

	ctx    context.Context // cancelled on client disconnect, shutdown or end
	cancel context.CancelFunc

	w  http.ResponseWriter
	rc *http.ResponseController

	writeMu sync.Mutex // serializes Write/Flush from any goroutine
	msgs    atomic.Int64

	// Sub is the subscriber that topics deliver to. sse.go and ws.go set it
	// with attach when they start their stream; it stays nil for streamed
	// responses. subMu orders attach against shutdown.
	Sub        subscriber
	subMu      sync.Mutex
	subClosing bool // shutdown ran; guarded by subMu
	// State holds kind-specific state (for example the WebSocket
	// connection). Only the file that owns the kind reads or writes it.
	State any

	endMu  sync.Mutex
	ended  bool
	onEnd  []func()
	closed atomic.Bool // set by shutdown
}

// Kind reports what the stream streams as.
func (s *stream) Kind() streamKind { return s.kind }

// Status is the HTTP status the stream started with (101 for WebSockets).
func (s *stream) Status() int { return s.status }

// Started is when the stream started.
func (s *stream) Started() time.Time { return s.started }

// Context is cancelled when the client disconnects, the server shuts down or
// the stream ends. Blocking calls (SSEHOLD, WSRECEIVE, FETCHNEXT) select on it.
func (s *stream) Context() context.Context { return s.ctx }

// CountMessage counts one event, chunk or message, for the logs.
func (s *stream) CountMessage() { s.msgs.Add(1) }

// Messages is how many messages CountMessage has counted.
func (s *stream) Messages() int64 { return s.msgs.Load() }

// Write writes p to the response and flushes it, holding the stream's write
// lock, so writes from several goroutines never interleave. It is for SSE
// and streamed responses; WebSockets write through their own connection.
// A HEAD request discards the body, so ErrBodyNotAllowed is not an error.
func (s *stream) Write(p []byte) error {
	if s.w == nil {
		return errStreamNoBody
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if _, err := s.w.Write(p); err != nil && !errors.Is(err, http.ErrBodyNotAllowed) {
		return err
	}
	return s.flushLocked()
}

// Flush flushes what has been written so far.
func (s *stream) Flush() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.flushLocked()
}

func (s *stream) flushLocked() error {
	if s.rc == nil {
		return nil
	}
	if err := s.rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

var errStreamNoBody = errors.New("this stream has no HTTP body to write to")

// OnEnd registers f to run once when the stream ends, in reverse order of
// registration. ws.go uses it to close the connection with 1000.
func (s *stream) OnEnd(f func()) {
	s.endMu.Lock()
	defer s.endMu.Unlock()
	if s.ended {
		go f()
		return
	}
	s.onEnd = append(s.onEnd, f)
}

// end runs the OnEnd hooks and cancels the stream's context. It is safe to
// call more than once.
func (s *stream) end() {
	s.endMu.Lock()
	if s.ended {
		s.endMu.Unlock()
		return
	}
	s.ended = true
	hooks := s.onEnd
	s.onEnd = nil
	s.endMu.Unlock()
	for i := len(hooks) - 1; i >= 0; i-- {
		hooks[i]()
	}
	s.cancel()
}

// shutdown is called by App.closeStreams when the server starts shutting
// down (Requirement 21.5): a subscriber is closed with 1001, and the
// stream's context is cancelled so SSEHOLD and WSRECEIVE return.
func (s *stream) shutdown() {
	if !s.closed.CompareAndSwap(false, true) {
		return
	}
	s.subMu.Lock()
	sub := s.Sub
	s.subClosing = true
	s.subMu.Unlock()
	if sub != nil {
		sub.close(1001, "SERVER SHUTTING DOWN")
	}
	s.cancel()
}

// attach sets the stream's subscriber. A WebSocket's subscriber only exists
// once the handshake is done, after the stream is registered, so shutdown
// can run in between: then attach closes it with 1001 itself. Exactly one of
// attach and shutdown closes it.
func (s *stream) attach(sub subscriber) {
	s.subMu.Lock()
	s.Sub = sub
	late := s.subClosing
	s.subMu.Unlock()
	if late {
		sub.close(1001, "SERVER SHUTTING DOWN")
	}
}

// requireHandler raises ?HTTP ERROR unless c is answering a ROUTE request
// (Requirement 21.4). name is the BASIC built-in, for the message.
func (c *Ctx) requireHandler(name string) {
	if c == nil || c.w == nil || c.r == nil || c.Req == nil {
		panic(Errorf(KindHTTP, "%s only works inside a ROUTE handler (structured mode), not in top-level code, EVERY or SPAWN", name))
	}
}

// currentStream is the request's stream, or nil before one has started.
func (c *Ctx) currentStream() *stream {
	if c == nil {
		return nil
	}
	return c.stream
}

// beginStream starts the request's stream as kind, or returns the stream
// that already started as that kind. name is the BASIC built-in that
// started it. For SSE and streamed responses it writes status and headers
// (middleware headers first, then headers) and flushes them; a WebSocket
// writes nothing, because WSAccept hijacks the connection next.
//
// It raises ?HTTP ERROR outside a ROUTE handler or when the response is
// already streaming as another kind, and responds 503 when too many streams
// are open (Requirement 21.2).
func (c *Ctx) beginStream(name string, kind streamKind, status int, headers *Map) *stream {
	c.requireHandler(name)
	if c.app != nil && c.app.streamsClosed.Load() {
		RespondNow(c, http.StatusServiceUnavailable, MapOf("error", "SERVER SHUTTING DOWN"))
	}
	if s := c.stream; s != nil {
		if s.kind != kind {
			panic(Errorf(KindHTTP, "%s cannot be used here: this response is already a %s stream, and one response streams one way only", name, s.kind))
		}
		return s
	}
	release, ok := acquireStreamSlot()
	if !ok {
		RespondNow(c, http.StatusServiceUnavailable, MapOf("error", "TOO MANY OPEN STREAMS"))
	}

	ctx, cancel := context.WithCancel(c.r.Context())
	s := &stream{
		kind:    kind,
		status:  status,
		started: time.Now(),
		ctx:     ctx,
		cancel:  cancel,
		w:       c.w,
	}
	s.OnEnd(release)
	s.OnEnd(registerConn(c, s))
	c.stream = s
	c.ctx = ctx
	playgroundStreamDeadline(c)

	if kind == streamWS {
		s.w = nil // WSAccept takes the connection over
		return s
	}
	s.rc = http.NewResponseController(c.w)
	h := c.w.Header()
	for _, k := range c.respOrder {
		h.Set(k, c.respHeaders[k])
	}
	if headers != nil {
		for _, k := range headers.Keys() {
			v, _ := headers.Get(k)
			h.Set(k, ToString(v))
		}
	}
	c.w.WriteHeader(status)
	_ = s.Flush()
	return s
}

// handlerEnd is how a handler finished, for finishStream.
type handlerEnd uint8

const (
	endReturn  handlerEnd = iota // RETURN, END, or the end of the handler
	endRespond                   // RESPOND
	endError                     // any error
)

// finishStream ends the request's stream once its handler has returned, in
// place of writeResponse (Requirement 21.3), and reports the status for
// OnFinish. abort is true when a streamed response ended in an error: the
// caller then panics with http.ErrAbortHandler, after OnFinish, so the client
// sees a cut-off response rather than a complete one.
func (c *Ctx) finishStream(how handlerEnd) (status int, abort bool) {
	s := c.stream
	if how == endRespond {
		Log(c, "ERROR", (&Error{Kind: KindHTTP, Message: "RESPOND after the response started streaming; the stream was closed instead"}).Error(), nil)
	}
	if how != endReturn && !s.closed.Load() {
		switch s.kind {
		case streamSSE:
			id := ""
			if c.Req != nil {
				id = c.Req.ID
			}
			sseWriteError(c, s, id)
		case streamChunked:
			abort = true
		case streamWS:
			wsCloseError(c, s)
		}
	}
	s.end()
	return s.status, abort
}

// Connected implements CONNECTED() (Requirement 18.4): TRUE while the
// current request's client is still connected.
func Connected(c *Ctx) bool {
	c.requireHandler("CONNECTED")
	if s := c.stream; s != nil {
		return s.ctx.Err() == nil
	}
	return c.r.Context().Err() == nil
}
