package rt

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Stream helpers for rip test (Requirement 21.7, design §4.13): SSEEVENTS
// and STREAMREQUEST.

// streamRequestGrace is how long STREAMREQUEST waits for a handler to
// return after it cancelled the request's context.
const streamRequestGrace = 2 * time.Second

// SSEEvents implements SSEEVENTS(text): an ARRAY of {"event", "data", "id"}.
// An event the text leaves incomplete is dropped, as a browser would.
func SSEEvents(text string) Value {
	r := bufio.NewReader(strings.NewReader(text))
	out := &Array{Items: []Value{}}
	lastID := ""
	for {
		ev, err := readSSE(r, 0, lastID)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				panic(Errorf(KindTypeMismatch, "SSEEVENTS could not parse this text: %v", err))
			}
			return out
		}
		lastID = ev.ID
		out.Items = append(out.Items, ev.Value())
	}
}

// streamRecorder is a ResponseWriter that is safe to read while the handler
// is still writing, which httptest.ResponseRecorder is not.
type streamRecorder struct {
	mu     sync.Mutex
	header http.Header
	snap   http.Header // headers as they were when the response started
	status int
	body   []byte
}

func (w *streamRecorder) Header() http.Header { return w.header }

func (w *streamRecorder) WriteHeader(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.startLocked(code)
}

func (w *streamRecorder) startLocked(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	w.snap = w.header.Clone()
}

func (w *streamRecorder) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.startLocked(http.StatusOK)
	w.body = append(w.body, p...)
	return len(p), nil
}

// Flush makes the recorder an http.Flusher, so streams can flush it.
func (w *streamRecorder) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.startLocked(http.StatusOK)
}

// result is what the client has received so far.
func (w *streamRecorder) result() (int, http.Header, []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.startLocked(http.StatusOK)
	return w.status, w.snap, append([]byte(nil), w.body...)
}

// DoStreamRequest implements STREAMREQUEST(method, path, ms [, body
// [, headers]]) and returns {status, headers, body} like REQUEST. It runs
// the handler in process and disconnects the client after ms milliseconds,
// by cancelling the request's context, unless the handler ends first.
func DoStreamRequest(c *Ctx, method, path string, ms Value, rest ...Value) Value {
	if !testRun() {
		panic(Errorf(KindHTTP, "STREAMREQUEST only works in tests: put it inside a TEST block and run rip test"))
	}
	n, ok := toMillis(ms)
	if !ok {
		panic(Errorf(KindTypeMismatch, `STREAMREQUEST needs a non-negative NUMBER of milliseconds to stay connected, like STREAMREQUEST("GET", "/events", 500); got %s %s`, TypeName(ms), ToString(ms)))
	}
	var body Value
	var headers *Map
	if len(rest) > 0 {
		body = rest[0]
	}
	if len(rest) > 1 && rest[1] != nil {
		h, ok := rest[1].(*Map)
		if !ok {
			panic(Errorf(KindTypeMismatch, `STREAMREQUEST's headers must be a MAP, like {"x-api-key": "secret"}; got %s`, TypeName(rest[1])))
		}
		headers = h
	}
	if c == nil {
		c = NewCtx(context.Background())
	}
	parent := context.Background()
	if c.ctx != nil {
		parent = c.ctx
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	r := newStreamTestRequest(ctx, method, path, body, headers)
	rec := &streamRecorder{header: http.Header{}}
	handler := c.App().Handler()

	done := make(chan struct{})
	go func() {
		defer close(done)
		// A streamed response that fails aborts with http.ErrAbortHandler,
		// which the real server swallows, so the client just sees the body
		// cut off. Any other panic is a 500, as net/http would close it.
		defer func() {
			if p := recover(); p != nil && p != http.ErrAbortHandler {
				rec.WriteHeader(http.StatusInternalServerError)
			}
		}()
		handler.ServeHTTP(rec, r)
	}()

	timer := time.NewTimer(time.Duration(n * float64(time.Millisecond)))
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		cancel()
		grace := time.NewTimer(streamRequestGrace)
		defer grace.Stop()
		select {
		case <-done:
		case <-grace.C:
		}
	}

	status, hdr, data := rec.result()
	res := &http.Response{StatusCode: status, Header: hdr}
	return streamResult(res, data)
}

// streamResult builds the {status, headers, body} map like Request does,
// except that an NDJSON body stays a STRING: it is many JSON values, one
// per line, even when only one line has arrived.
func streamResult(res *http.Response, data []byte) *Map {
	hdrs := NewMap()
	for _, k := range sortedHeaderKeys(res.Header) {
		hdrs.Set(strings.ToLower(k), strings.Join(res.Header[k], ", "))
	}
	ct := res.Header.Get("Content-Type")
	var body Value
	if isLineJSON(ct) {
		if len(data) > 0 {
			body = string(data)
		}
	} else {
		body = responseValue(ct, data)
	}
	return MapOf("status", int64(res.StatusCode), "headers", hdrs, "body", body)
}

// isLineJSON reports whether contentType is NDJSON or JSON Lines.
func isLineJSON(contentType string) bool {
	ct := strings.ToLower(contentType)
	return strings.Contains(ct, "ndjson") || strings.Contains(ct, "jsonl")
}

// newStreamTestRequest builds the in-process request STREAMREQUEST sends,
// following the same rules as REQUEST (see App.Request in expect.go).
func newStreamTestRequest(ctx context.Context, method, path string, body Value, headers *Map) *http.Request {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		panic(Errorf(KindTypeMismatch, `STREAMREQUEST needs an HTTP method, like STREAMREQUEST("GET", "/events", 500)`))
	}
	if !strings.HasPrefix(path, "/") {
		panic(Errorf(KindTypeMismatch, `STREAMREQUEST needs a path that starts with /, like STREAMREQUEST("GET", "/events", 500); got %q`, path))
	}
	var rd io.Reader = http.NoBody
	if body != nil {
		if s, ok := body.(string); ok {
			rd = strings.NewReader(s)
		} else {
			data, err := marshalValue(body)
			if err != nil {
				panic(Errorf(KindTypeMismatch, "STREAMREQUEST cannot send this %s body as JSON: %v", TypeName(body), err))
			}
			rd = bytes.NewReader(data)
		}
	}
	r, err := http.NewRequestWithContext(ctx, method, "http://rip.test"+path, rd)
	if err != nil {
		panic(Errorf(KindTypeMismatch, "STREAMREQUEST cannot send %s %s: %v", method, path, err))
	}
	r.RemoteAddr = testRemoteAddr
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if headers != nil {
		for _, k := range headers.Keys() {
			v, _ := headers.Get(k)
			r.Header.Set(k, ToString(v))
		}
	}
	return r
}
