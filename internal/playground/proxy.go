package playground

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// watchdogGrace is how much longer than RequestTimeout the host waits before
// it decides a program has stopped responding (design §5).
const watchdogGrace = time.Second

// streamTimeout is how long a stream may stay open in the playground
// (Requirement 21.6). It replaces the request timeout once a request is known
// to be a stream; the host adds watchdogGrace so the program's own 60 s
// deadline fires first. A variable so tests can shorten it.
var streamTimeout = 60 * time.Second

// trappedBody is the 508 answer for a request the watchdog had to kill.
var trappedBody = map[string]string{"error": "TRAPPED IN AN ETERNAL GOTO LOOP"}

// proxy forwards /p/<id>/… to the program's process, with the /p/<id>
// prefix stripped. A request that outlives RequestTimeout + 1 s means the
// program is stuck: it is killed and restarted, and the request gets 508.
//
// Streams are different (Requirement 21.6). A request is a stream when it
// asks for one (Accept: text/event-stream, or a WebSocket upgrade) or when
// the program answers with one (text/event-stream, 101 Switching Protocols,
// or a response with no length). A stream is passed through unbuffered, gets
// streamTimeout + 1 s instead of the watchdog, and is logged as STREAM OPEN
// and STREAM CLOSED (n messages, d s). The program ends its own stream at
// 60 s (rt.playgroundStreamDeadline), so the host's limit is the backstop.
func (s *Server) proxy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sb := s.lookup(id)
	if sb == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "THIS PROGRAM HAS PASSED ON"})
		return
	}
	sb.touch()
	if sb.currentState() != stateRunning {
		s.makeRoom(sb)
	}
	if err := sb.ensureRunning(); err != nil {
		if errors.Is(err, errStartLoop) {
			writeJSON(w, http.StatusLoopDetected, trappedBody)
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	port, cmd, ok := sb.target()
	if !ok {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "THIS PROGRAM IS NOT RESPONDING"})
		return
	}

	start := time.Now()
	prefix := "/p/" + id
	errStuck := errors.New("request exceeded its deadline")
	errStreamEnd := errors.New("stream reached its time limit")
	ctx, cancel := context.WithCancelCause(r.Context())
	defer cancel(nil)

	// A stream gets the 60 s stream context instead of the request watchdog.
	// The request timer starts first; as soon as the request or the response
	// shows that this is a stream, it is swapped for the stream timer.
	var (
		mu          sync.Mutex
		streaming   bool
		streamStart time.Time
	)
	timer := time.AfterFunc(s.cfg.Limits.RequestTimeout+watchdogGrace, func() {
		mu.Lock()
		defer mu.Unlock()
		if !streaming {
			cancel(errStuck)
		}
	})
	startStream := func(kind string) {
		mu.Lock()
		defer mu.Unlock()
		if streaming {
			return
		}
		streaming = true
		streamStart = time.Now()
		timer.Stop()
		timer = time.AfterFunc(streamTimeout+watchdogGrace, func() { cancel(errStreamEnd) })
		sb.logs.add("request", fmt.Sprintf("STREAM OPEN %s %s (%s)", r.Method, stripPrefix(r.URL.RequestURI(), prefix), kind))
	}
	defer func() {
		mu.Lock()
		timer.Stop()
		mu.Unlock()
	}()
	stuck := func() bool {
		return errors.Is(context.Cause(ctx), errStuck) && r.Context().Err() == nil
	}
	trapped := false
	rec := &statusRecorder{ResponseWriter: w}
	if kind := requestStreamKind(r); kind != "" {
		startStream(kind)
	}
	rp := &httputil.ReverseProxy{
		Transport: s.proxyTransport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
			pr.Out.URL.Path = stripPrefix(pr.In.URL.Path, prefix)
			if pr.In.URL.RawPath != "" {
				pr.Out.URL.RawPath = stripPrefix(pr.In.URL.RawPath, prefix)
			}
			pr.SetXForwarded()
			pr.Out.Header.Set("X-Forwarded-Prefix", prefix)
		},
		// Send every write on at once, so SSE events and chunks are not held
		// back in a buffer.
		FlushInterval: -1,
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode == http.StatusSwitchingProtocols {
				rec.upgraded.Store(true)
			}
			if kind := responseStreamKind(resp); kind != "" {
				startStream(kind)
			}
			// The program shares the playground's origin; a sandboxed CSP
			// keeps any HTML it serves away from that origin.
			resp.Header.Set("Content-Security-Policy", "sandbox")
			resp.Header.Set("X-Content-Type-Options", "nosniff")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if stuck() {
				trapped = true
				writeJSON(w, http.StatusLoopDetected, trappedBody)
				return
			}
			if r.Context().Err() != nil {
				return // the client went away
			}
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "THIS PROGRAM IS NOT RESPONDING"})
		},
	}
	rp.ServeHTTP(rec, r.WithContext(ctx))
	mu.Lock()
	wasStream, opened := streaming, streamStart
	mu.Unlock()
	if wasStream {
		sb.logs.add("request", fmt.Sprintf("STREAM CLOSED (%d messages, %d s)", rec.messages.Load(), int(time.Since(opened).Seconds())))
	}

	status := rec.status
	if status == 0 {
		status = http.StatusOK
	}
	if rec.upgraded.Load() {
		status = http.StatusSwitchingProtocols
	}
	sb.logs.add("request", fmt.Sprintf("%s %s → %d (%d MS)", r.Method, stripPrefix(r.URL.RequestURI(), prefix),
		status, time.Since(start).Milliseconds()))
	if trapped {
		// The 508 is written; kill and restart before this handler returns, so the
		// next request finds the new process.
		sb.restartIf(cmd, fmt.Sprintf("?WATCHDOG — %s %s ran longer than %s, so the program was killed and restarted",
			r.Method, stripPrefix(r.URL.Path, prefix), s.cfg.Limits.RequestTimeout+watchdogGrace))
	}
}

// requestStreamKind names the kind of stream a request asks for, or "".
func requestStreamKind(r *http.Request) string {
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return "websocket"
	}
	for _, a := range strings.Split(r.Header.Get("Accept"), ",") {
		mt, _, _ := strings.Cut(a, ";")
		if strings.EqualFold(strings.TrimSpace(mt), "text/event-stream") {
			return "sse"
		}
	}
	return ""
}

// responseStreamKind names the kind of stream a response is, or "". A
// WebSocket upgrade, an event stream and a chunked response with no length
// all count.
func responseStreamKind(resp *http.Response) string {
	ct, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	switch {
	case resp.StatusCode == http.StatusSwitchingProtocols:
		return "websocket"
	case strings.EqualFold(strings.TrimSpace(ct), "text/event-stream"):
		return "sse"
	case resp.ContentLength < 0 && resp.Request != nil && resp.Request.Method != http.MethodHead:
		return "chunked"
	}
	return ""
}

func stripPrefix(path, prefix string) string {
	rest := strings.TrimPrefix(path, prefix)
	if rest == "" || rest[0] != '/' {
		rest = "/" + rest
	}
	return rest
}

// statusRecorder remembers the status code for the request log line.
type statusRecorder struct {
	http.ResponseWriter
	status int

	messages atomic.Int64 // writes to the client, counted as messages
	upgraded atomic.Bool  // the program answered 101 Switching Protocols
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	r.messages.Add(1)
	return r.ResponseWriter.Write(p)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
