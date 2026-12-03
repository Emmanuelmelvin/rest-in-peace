package rt

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Outbound streams (Requirement 19.5, design §4.13): FETCHOPEN, FETCHNEXT and
// FETCHCLOSE.
//
// Owned by task 10.2 (docs/phase9-11-tracks.md, track H). They use the same
// transport as FETCH (the fetchDialer hook in fetch.go, which the playground
// points at the SSRF guard), readSSE from sseparse.go for text/event-stream,
// and close what is still open when the request ends.

// fetchStreamMaxItem caps one item (one line or one SSE event), in bytes.
const fetchStreamMaxItem = 1 << 20

type fetchItemKind uint8

const (
	fetchItemLines  fetchItemKind = iota // any other type: a STRING per line
	fetchItemJSON                        // application/x-ndjson, application/jsonl
	fetchItemEvents                      // text/event-stream
)

// fetchStream is one open outbound response.
type fetchStream struct {
	mu     sync.Mutex // serializes FETCHNEXT calls on this handle
	kind   fetchItemKind
	body   io.ReadCloser
	rd     *bufio.Reader
	lastID string
	ctx    context.Context
	cancel context.CancelFunc
	done   bool // closed, or read to the end
}

// close ends the stream. It is safe to call from any goroutine, any number of
// times. It does not take mu, so it can interrupt a FETCHNEXT that is blocked.
func (s *fetchStream) close() {
	s.cancel()
	_ = s.body.Close()
}

// fetchStreamSet holds the streams one Ctx has opened.
type fetchStreamSet struct {
	mu      sync.Mutex
	streams map[string]*fetchStream
}

var (
	fetchSets   sync.Map // *Ctx -> *fetchStreamSet
	fetchHandle atomic.Uint64
)

// fetchSetFor returns c's stream set. The first time, it also registers the
// automatic close for when the request ends.
func fetchSetFor(c *Ctx) *fetchStreamSet {
	if v, ok := fetchSets.Load(c); ok {
		return v.(*fetchStreamSet)
	}
	set := &fetchStreamSet{streams: map[string]*fetchStream{}}
	v, loaded := fetchSets.LoadOrStore(c, set)
	if loaded {
		return v.(*fetchStreamSet)
	}
	c.OnFinish(func(int) {
		fetchSets.Delete(c)
		set.mu.Lock()
		all := make([]*fetchStream, 0, len(set.streams))
		for _, s := range set.streams {
			all = append(all, s)
		}
		set.mu.Unlock()
		for _, s := range all {
			s.close()
		}
	})
	return set
}

// FetchOpen implements FETCHOPEN(url [, options]) and returns
// {"status", "headers", "handle"}.
//
// The options are the same as FETCH's. "timeout" limits the wait for the
// response headers only; once they arrive the stream stays open until it ends,
// FETCHCLOSE, or the request ends.
func FetchOpen(c *Ctx, url string, opts ...Value) Value {
	method := "GET"
	var reqBody io.Reader
	var reqHeaders *Map
	timeout := fetchDefaultTimeout

	if len(opts) > 0 && opts[0] != nil {
		m, ok := opts[0].(*Map)
		if !ok {
			panic(Errorf(KindTypeMismatch,
				"FETCHOPEN options must be a MAP like {\"method\": \"POST\", \"body\": data}, got %s",
				TypeName(opts[0])))
		}
		if v, ok := m.Get("method"); ok && v != nil {
			s, ok := v.(string)
			if !ok {
				panic(Errorf(KindTypeMismatch,
					"FETCHOPEN options.method must be a STRING like \"POST\", got %s", TypeName(v)))
			}
			method = strings.ToUpper(s)
		}
		if v, ok := m.Get("headers"); ok && v != nil {
			hm, ok := v.(*Map)
			if !ok {
				panic(Errorf(KindTypeMismatch,
					"FETCHOPEN options.headers must be a MAP, got %s", TypeName(v)))
			}
			reqHeaders = hm
		}
		if v, ok := m.Get("body"); ok && v != nil {
			if s, isStr := v.(string); isStr {
				reqBody = strings.NewReader(s)
			} else {
				encoded, err := marshalValue(v)
				if err != nil {
					panic(Errorf(KindInternal,
						"FETCHOPEN could not encode body as JSON — %s", err.Error()))
				}
				reqBody = strings.NewReader(string(encoded))
				if reqHeaders == nil {
					reqHeaders = NewMap()
				}
				if _, has := headerGet(reqHeaders, "content-type"); !has {
					reqHeaders.Set("content-type", "application/json")
				}
			}
		}
		if v, ok := m.Get("timeout"); ok && v != nil {
			secs, _, _, numOk := numFloat(v)
			if !numOk {
				panic(Errorf(KindTypeMismatch,
					"FETCHOPEN options.timeout must be a NUMBER of seconds like 5 or 0.5, got %s",
					TypeName(v)))
			}
			if secs <= 0 {
				panic(Errorf(KindTypeMismatch,
					"FETCHOPEN options.timeout must be greater than zero, got %g", secs))
			}
			timeout = time.Duration(secs * float64(time.Second))
		}
	}

	parent := context.Background()
	if c != nil {
		parent = c.Context()
	}
	ctx, cancel := context.WithCancel(parent)

	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		cancel()
		panic(Errorf(KindHTTP, "FETCHOPEN could not create request for %q — %s", url, err.Error()))
	}
	for _, k := range reqHeaders.Keys() {
		v, _ := reqHeaders.Get(k)
		req.Header.Set(k, ToString(v))
	}

	transport := http.DefaultTransport
	if fetchDialer != nil {
		transport = fetchDialer()
	}
	client := &http.Client{Transport: transport}

	// The timeout covers the wait for the headers only.
	var timedOut atomic.Bool
	timer := time.AfterFunc(timeout, func() {
		timedOut.Store(true)
		cancel()
	})
	resp, err := client.Do(req)
	timer.Stop()
	if err != nil {
		cancel()
		if timedOut.Load() {
			panic(Errorf(KindHTTP,
				"FETCHOPEN timed out after %s waiting for the response — increase options.timeout or check the remote URL", timeout))
		}
		if parent.Err() != nil {
			panic(Errorf(KindHTTP,
				"FETCHOPEN was cancelled — the request context was cancelled before the response arrived"))
		}
		panic(Errorf(KindHTTP, "FETCHOPEN failed for %q — %s", url, err.Error()))
	}
	// The timer may have fired just as Do returned; the stream is then dead.
	if timedOut.Load() {
		_ = resp.Body.Close()
		cancel()
		panic(Errorf(KindHTTP,
			"FETCHOPEN timed out after %s waiting for the response — increase options.timeout or check the remote URL", timeout))
	}

	s := &fetchStream{
		kind:   fetchKindOf(resp.Header.Get("Content-Type")),
		body:   resp.Body,
		rd:     bufio.NewReader(resp.Body),
		ctx:    ctx,
		cancel: cancel,
	}
	handle := "fs-" + strconv.FormatUint(fetchHandle.Add(1), 10)
	set := fetchSetFor(c)
	set.mu.Lock()
	set.streams[handle] = s
	set.mu.Unlock()

	headers := NewMap()
	for k, vs := range resp.Header {
		if len(vs) > 0 {
			headers.Set(strings.ToLower(k), vs[0])
		}
	}
	return MapOf(
		"status", int64(resp.StatusCode),
		"headers", headers,
		"handle", handle,
	)
}

// fetchKindOf picks how items are read from the response Content-Type.
func fetchKindOf(contentType string) fetchItemKind {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mt = strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	}
	switch mt {
	case "text/event-stream":
		return fetchItemEvents
	case "application/x-ndjson", "application/jsonl":
		return fetchItemJSON
	}
	return fetchItemLines
}

// lookupFetchStream finds a handle that c opened, or raises ?HTTP ERROR.
func lookupFetchStream(c *Ctx, name, handle string) *fetchStream {
	if v, ok := fetchSets.Load(c); ok {
		set := v.(*fetchStreamSet)
		set.mu.Lock()
		s := set.streams[handle]
		set.mu.Unlock()
		if s != nil {
			return s
		}
	}
	panic(Errorf(KindHTTP,
		"%s got %q, which is not an open stream handle — use the \"handle\" from FETCHOPEN in this request", name, handle))
}

// FetchNext implements FETCHNEXT(handle): the next item, or NIL at the end.
func FetchNext(c *Ctx, handle string) Value {
	s := lookupFetchStream(c, "FETCHNEXT", handle)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done {
		return nil
	}
	v, ok := s.next()
	if !ok {
		s.done = true
		s.close()
		return nil
	}
	return v
}

// next reads one item. ok is false at the end of the stream, or when the
// stream was closed or its context ended.
func (s *fetchStream) next() (v Value, ok bool) {
	switch s.kind {
	case fetchItemEvents:
		ev, err := readSSE(s.rd, fetchStreamMaxItem, s.lastID)
		if err != nil {
			s.fail(err)
			return nil, false
		}
		s.lastID = ev.ID
		return ev.Value(), true
	case fetchItemJSON:
		for {
			line, err := s.readLine()
			if err != nil {
				s.fail(err)
				return nil, false
			}
			if strings.TrimSpace(line) == "" {
				continue
			}
			val, jerr := decodeJSON([]byte(line))
			if jerr != nil {
				s.close()
				panic(Errorf(KindHTTP,
					"FETCHNEXT read a line that is not valid JSON — %s", jerr.Error()))
			}
			return val, true
		}
	default:
		line, err := s.readLine()
		if err != nil {
			s.fail(err)
			return nil, false
		}
		return line, true
	}
}

// fail handles a read error: a clean end or a deliberate close gives (NIL),
// anything else raises ?HTTP ERROR.
func (s *fetchStream) fail(err error) {
	if errors.Is(err, io.EOF) || s.ctx.Err() != nil {
		return
	}
	s.close()
	if errors.Is(err, errSSEItemTooLarge) || errors.Is(err, errFetchLineTooLarge) {
		panic(Errorf(KindHTTP,
			"FETCHNEXT read an item larger than 1 MB — the remote stream must send smaller items"))
	}
	panic(Errorf(KindHTTP, "FETCHNEXT could not read the stream — %s", err.Error()))
}

var errFetchLineTooLarge = errors.New("a line is larger than the limit")

// readLine reads one line without its LF or CRLF ending. A last line with no
// ending is returned; io.EOF comes only when nothing is left.
func (s *fetchStream) readLine() (string, error) {
	var buf []byte
	for {
		frag, err := s.rd.ReadSlice('\n')
		buf = append(buf, frag...)
		if len(buf) > fetchStreamMaxItem+2 {
			return "", errFetchLineTooLarge
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			if errors.Is(err, io.EOF) && len(buf) > 0 {
				break
			}
			return "", err
		}
		break
	}
	buf = []byte(strings.TrimSuffix(strings.TrimSuffix(string(buf), "\n"), "\r"))
	if len(buf) > fetchStreamMaxItem {
		return "", errFetchLineTooLarge
	}
	return string(buf), nil
}

// FetchClose implements FETCHCLOSE(handle). Closing a stream twice is fine.
func FetchClose(c *Ctx, handle string) Value {
	s := lookupFetchStream(c, "FETCHCLOSE", handle)
	s.close()
	return nil
}
