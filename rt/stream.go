package rt

import (
	"net/http"
	"strings"
)

// Streamed responses (Requirement 19.1–19.4, design §4.13): STREAMSTART,
// STREAMWRITE and STREAMLINE.
//
// All three start the response through c.beginStream, which writes the status
// and headers, rejects mixing with SSE (Requirement 19.4) and takes a stream
// slot. An error after the start aborts the response (finishStream).

const (
	streamTextType   = "text/plain; charset=utf-8"
	streamNDJSONType = "application/x-ndjson"
)

// StreamStart implements STREAMSTART([status [, headers]]) (Requirement 19.1).
func StreamStart(c *Ctx, rest ...Value) Value {
	c.requireHandler("STREAMSTART")
	status := http.StatusOK
	var headers *Map
	if len(rest) > 0 && rest[0] != nil {
		n, ok := toInt(rest[0])
		if !ok || n < 200 || n > 599 {
			panic(Errorf(KindTypeMismatch, "STREAMSTART needs an HTTP status from 200 to 599, like STREAMSTART(200), got %s %s", TypeName(rest[0]), ToString(rest[0])))
		}
		status = int(n)
	}
	if len(rest) > 1 && rest[1] != nil {
		m, ok := rest[1].(*Map)
		if !ok {
			panic(Errorf(KindTypeMismatch, "STREAMSTART needs its headers as a MAP, like {\"Content-Type\": \"text/csv\"}, got %s", TypeName(rest[1])))
		}
		headers = m
	}
	startChunked(c, "STREAMSTART", status, headers, streamTextType)
	return nil
}

// StreamWrite implements STREAMWRITE(value) (Requirement 19.2).
func StreamWrite(c *Ctx, v Value) Value {
	c.requireHandler("STREAMWRITE")
	s := startChunked(c, "STREAMWRITE", http.StatusOK, nil, streamTextType)
	var out string
	if str, ok := v.(string); ok {
		out = str
	} else {
		out = JSONStringify(v)
	}
	writeChunk(s, "STREAMWRITE", out)
	return nil
}

// StreamLine implements STREAMLINE(value): one line of NDJSON (Requirement 19.3).
func StreamLine(c *Ctx, v Value) Value {
	c.requireHandler("STREAMLINE")
	s := startChunked(c, "STREAMLINE", http.StatusOK, nil, streamNDJSONType)
	writeChunk(s, "STREAMLINE", JSONStringify(v)+"\n")
	return nil
}

// startChunked starts (or returns) the chunked stream. contentType is the
// default, used unless the caller's headers or middleware already set one.
func startChunked(c *Ctx, name string, status int, headers *Map, contentType string) *stream {
	if s := c.currentStream(); s != nil {
		return c.beginStream(name, streamChunked, status, headers)
	}
	if !hasContentType(c, headers) {
		out := NewMap()
		if headers != nil {
			for _, k := range headers.Keys() {
				v, _ := headers.Get(k)
				out.Set(k, v)
			}
		}
		out.Set("Content-Type", contentType)
		headers = out
	}
	return c.beginStream(name, streamChunked, status, headers)
}

func hasContentType(c *Ctx, headers *Map) bool {
	for k := range c.respHeaders {
		if strings.EqualFold(k, "Content-Type") {
			return true
		}
	}
	if headers != nil {
		for _, k := range headers.Keys() {
			if strings.EqualFold(k, "Content-Type") {
				return true
			}
		}
	}
	return false
}

// writeChunk writes and flushes one chunk. A client that has gone is not an
// error: the handler's CONNECTED() loop ends on its own.
func writeChunk(s *stream, name, data string) {
	if err := s.Write([]byte(data)); err != nil {
		if s.Context().Err() != nil {
			return
		}
		panic(Errorf(KindHTTP, "%s could not write to the client: %v", name, err))
	}
	s.CountMessage()
}
