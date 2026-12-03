package rt

import (
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Server-Sent Events (Requirement 18, design §4.13): SSESTART, SSESEND,
// SSEHOLD, the 15 s ": ping" heartbeat, the SSE subscriber for topics, and
// the error event sent when a handler fails after the stream started.
//
// Owned by task 9.1 (docs/phase9-11-tracks.md, track A). The stream starts
// with c.beginStream(…, streamSSE, 200, headers) and writes with s.Write,
// which serializes and flushes. s.Sub is the SSE subscriber, so SUBSCRIBE
// and shutdown reach it.

// sseHeartbeat is the idle interval between ": ping" comments (Requirement
// 18.5). It is a variable so tests can shorten it.
var sseHeartbeat = 15 * time.Second

// sseQueueSize is the bounded send queue of one subscriber (Requirement 21.1).
const sseQueueSize = 256

// sseState is the SSE-specific state of a stream (stream.State).
type sseState struct {
	s     *stream
	queue chan []byte
	stop  chan struct{}
	wg    sync.WaitGroup
	once  sync.Once

	// lastWrite is when an event was last written (UnixNano), so the
	// heartbeat only pings an idle stream.
	lastWrite atomic.Int64

	// gate, when set, makes the writer goroutine wait for it to close
	// before it writes. Tests use it to stall the writer.
	gate atomic.Pointer[chan struct{}]
}

// write sends one frame and records the time for the heartbeat.
func (st *sseState) write(b []byte) error {
	err := st.s.Write(b)
	st.lastWrite.Store(time.Now().UnixNano())
	return err
}

// sseStream starts the request's SSE stream, or returns the one already
// started. SUBSCRIBE (hub.go) calls it too, so the stream's subscriber is
// always set.
func (c *Ctx) sseStream(name string) *stream {
	return c.startSSE(name, nil, -1)
}

// startSSE is sseStream with the SSESTART options: extra headers and the
// retry in milliseconds (-1 for none). Both apply only when this call
// starts the stream.
func (c *Ctx) startSSE(name string, headers *Map, retry int64) *stream {
	c.requireHandler(name)
	if s := c.stream; s != nil && s.kind == streamSSE {
		return s
	}
	h := MapOf("Content-Type", "text/event-stream", "Cache-Control", "no-cache", "X-Accel-Buffering", "no")
	if headers != nil {
		for _, k := range headers.Keys() {
			v, _ := headers.Get(k)
			h.Set(k, v)
		}
	}
	s := c.beginStream(name, streamSSE, 200, h)
	if s.State != nil {
		return s
	}
	st := &sseState{s: s, queue: make(chan []byte, sseQueueSize), stop: make(chan struct{})}
	st.lastWrite.Store(time.Now().UnixNano())
	s.State = st
	s.attach(st)
	if retry >= 0 {
		_ = st.write([]byte("retry: " + strconv.FormatInt(retry, 10) + "\n\n"))
	}
	st.wg.Add(2)
	go st.writer()
	go st.heartbeat()
	// Runs before beginStream's own hooks and before the context is
	// cancelled: no goroutine writes once the handler's request has ended.
	s.OnEnd(st.halt)
	return s
}

// halt stops the writer and heartbeat goroutines and waits for them.
func (st *sseState) halt() {
	st.once.Do(func() { close(st.stop) })
	st.wg.Wait()
}

func (st *sseState) writer() {
	defer st.wg.Done()
	for {
		select {
		case <-st.stop:
			return
		case <-st.s.ctx.Done():
			return
		case b := <-st.queue:
			if g := st.gate.Load(); g != nil {
				select {
				case <-*g:
				case <-st.stop:
					return
				}
			}
			if err := st.write(b); err != nil {
				st.s.cancel() // the client is gone
				return
			}
			st.s.CountMessage()
		}
	}
}

// heartbeat sends ": ping" once the stream has been idle for sseHeartbeat
// (Requirement 18.5), so proxies and browsers keep the connection open.
func (st *sseState) heartbeat() {
	defer st.wg.Done()
	t := time.NewTimer(sseHeartbeat)
	defer t.Stop()
	for {
		select {
		case <-st.stop:
			return
		case <-st.s.ctx.Done():
			return
		case <-t.C:
			idle := time.Since(time.Unix(0, st.lastWrite.Load()))
			if idle >= sseHeartbeat {
				if err := st.write([]byte(": ping\n\n")); err != nil {
					st.s.cancel()
					return
				}
				idle = 0
			}
			t.Reset(sseHeartbeat - idle)
		}
	}
}

// deliver queues one published value as an event (Requirement 21.1).
func (st *sseState) deliver(topic string, v Value, event string) bool {
	if event == "" {
		event = "message"
	}
	select {
	case st.queue <- sseFrame(v, event, ""):
		return true
	default:
		return false
	}
}

// close ends the stream: SSE has no close code, so the handler's SSEHOLD
// returns and the response ends.
func (st *sseState) close(code int, reason string) { st.s.cancel() }

// sseFrame builds one event. event and id must already be checked.
func sseFrame(data Value, event, id string) []byte {
	var b strings.Builder
	if event != "" {
		b.WriteString("event: " + event + "\n")
	}
	if id != "" {
		b.WriteString("id: " + id + "\n")
	}
	text, ok := data.(string)
	if !ok {
		text = JSONStringify(data)
	}
	// One data line per line, so the value can never end the event early.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		b.WriteString("data: " + line + "\n")
	}
	b.WriteString("\n")
	return []byte(b.String())
}

// sseField checks an optional event or id argument (Requirement 18.1).
func sseField(name, field string, v Value) string {
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		panic(Errorf(KindTypeMismatch, "%s: %s must be a STRING, got %s", name, field, TypeName(v)))
	}
	if strings.ContainsAny(s, "\r\n") {
		panic(Errorf(KindTypeMismatch, "%s: %s cannot contain a line break; it would let a value start a fake event", name, field))
	}
	return s
}

// SSEStart implements SSESTART([options]) (Requirement 18.2).
func SSEStart(c *Ctx, opts ...Value) Value {
	c.requireHandler("SSESTART")
	var headers *Map
	retry := int64(-1)
	if len(opts) > 0 && opts[0] != nil {
		m, ok := opts[0].(*Map)
		if !ok {
			panic(Errorf(KindTypeMismatch, `SSESTART options must be a MAP like {"retry": 3000}, got %s`, TypeName(opts[0])))
		}
		if v, ok := m.Get("retry"); ok && v != nil {
			n, isInt := v.(int64)
			if f, isNum := v.(float64); isNum && f == float64(int64(f)) {
				n, isInt = int64(f), true
			}
			if !isInt || n < 0 {
				panic(Errorf(KindTypeMismatch, `SSESTART "retry" must be a non-negative INTEGER of milliseconds, got %s`, ToString(v)))
			}
			retry = n
		}
		if v, ok := m.Get("headers"); ok && v != nil {
			hm, isMap := v.(*Map)
			if !isMap {
				panic(Errorf(KindTypeMismatch, `SSESTART "headers" must be a MAP, got %s`, TypeName(v)))
			}
			headers = hm
		}
	}
	c.startSSE("SSESTART", headers, retry)
	return nil
}

// SSESend implements SSESEND(data [, event [, id]]) (Requirement 18.1).
// event and id arrive as Go strings when given.
func SSESend(c *Ctx, data Value, rest ...Value) Value {
	c.requireHandler("SSESEND")
	var event, id string
	if len(rest) > 0 {
		event = sseField("SSESEND", "event", rest[0])
	}
	if len(rest) > 1 {
		id = sseField("SSESEND", "id", rest[1])
	}
	s := c.startSSE("SSESEND", nil, -1)
	if err := s.State.(*sseState).write(sseFrame(data, event, id)); err != nil {
		return nil // the client has gone; CONNECTED() now reports FALSE
	}
	s.CountMessage()
	return nil
}

// SSEHold implements SSEHOLD() (Requirement 18.3). It starts the stream if
// needed and returns when the client disconnects or the server shuts down.
func SSEHold(c *Ctx) Value {
	c.requireHandler("SSEHOLD")
	s := c.startSSE("SSEHOLD", nil, -1)
	<-s.Context().Done()
	return nil
}

// sseWriteError sends event: error with {"error": "INTERNAL ERROR",
// "requestId": requestID} when a handler fails after its SSE stream started
// (Requirement 21.3). finishStream calls it; the stream ends right after.
func sseWriteError(c *Ctx, s *stream, requestID string) {
	body := MapOf("error", "INTERNAL ERROR", "requestId", requestID)
	write := s.Write
	if st, ok := s.State.(*sseState); ok {
		write = st.write
	}
	if err := write(sseFrame(body, "error", "")); err == nil {
		s.CountMessage()
	}
}
