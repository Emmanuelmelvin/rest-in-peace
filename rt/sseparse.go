package rt

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
)

// The SSE parser shared by FETCHNEXT (fetchstream.go) and SSEEVENTS
// (expect_stream.go). Task 9.0 wrote it in full. It follows the WHATWG
// "event stream interpretation" rules:
//
//   - lines end with CRLF, LF or CR;
//   - a line starting with ":" is a comment;
//   - "field: value" (one space after the colon is dropped) or "field" alone;
//   - data lines are joined with "\n"; an empty line dispatches the event;
//   - an event with no data lines is not dispatched;
//   - an id containing NUL is ignored; retry must be all digits;
//   - an event that has not been dispatched when the stream ends is dropped.

// sseEvent is one parsed server-sent event.
type sseEvent struct {
	Event string // "message" when the stream gave no event name
	Data  string
	ID    string // the last event ID seen on the stream so far
	Retry int    // the retry field in milliseconds, or -1 when absent
}

// Value returns the event as the BASIC map {"event", "data", "id"}.
func (e sseEvent) Value() *Map {
	return MapOf("event", e.Event, "data", e.Data, "id", e.ID)
}

// errSSEItemTooLarge is returned when one line or one event's data is
// larger than maxItem bytes.
var errSSEItemTooLarge = errors.New("an event is larger than the limit")

// readSSE reads the next event from r. It returns io.EOF when the stream
// ends with no further complete event. maxItem caps one line and one
// event's data, in bytes; 0 means 1 MB.
//
// lastID carries the last event ID between calls, as the spec requires:
// pass the ID of the previous event (or "" for the first).
func readSSE(r *bufio.Reader, maxItem int, lastID string) (sseEvent, error) {
	if maxItem <= 0 {
		maxItem = 1 << 20
	}
	ev := sseEvent{ID: lastID, Retry: -1}
	var data strings.Builder
	hasData := false
	for {
		line, err := readSSELine(r, maxItem)
		if err != nil {
			if errors.Is(err, io.EOF) && line == "" {
				return sseEvent{}, io.EOF
			}
			if !errors.Is(err, io.EOF) {
				return sseEvent{}, err
			}
			// A last line with no line ending: the event is still incomplete,
			// so the spec drops it.
			return sseEvent{}, io.EOF
		}
		if line == "" {
			if !hasData {
				ev.Event = ""
				continue
			}
			ev.Data = data.String()
			if ev.Event == "" {
				ev.Event = "message"
			}
			return ev, nil
		}
		if line[0] == ':' {
			continue
		}
		field, value := line, ""
		if i := strings.IndexByte(line, ':'); i >= 0 {
			field, value = line[:i], line[i+1:]
			value = strings.TrimPrefix(value, " ")
		}
		switch field {
		case "event":
			ev.Event = value
		case "data":
			if hasData {
				data.WriteByte('\n')
			}
			data.WriteString(value)
			hasData = true
			if data.Len() > maxItem {
				return sseEvent{}, errSSEItemTooLarge
			}
		case "id":
			if !strings.ContainsRune(value, 0) {
				ev.ID = value
			}
		case "retry":
			if n, err := strconv.Atoi(value); err == nil && n >= 0 && isAllDigits(value) {
				ev.Retry = n
			}
		}
	}
}

// readSSELine reads one line without its ending (CRLF, LF or CR). A UTF-8
// byte order mark at the start of a line is dropped. The error is io.EOF,
// with the partial line, when the stream ends before a line ending.
func readSSELine(r *bufio.Reader, max int) (string, error) {
	var b strings.Builder
	for {
		c, err := r.ReadByte()
		if err != nil {
			return b.String(), err
		}
		switch c {
		case '\n':
			return trimBOM(b.String()), nil
		case '\r':
			if next, err := r.Peek(1); err == nil && next[0] == '\n' {
				_, _ = r.ReadByte()
			}
			return trimBOM(b.String()), nil
		}
		if b.Len() >= max {
			return "", errSSEItemTooLarge
		}
		b.WriteByte(c)
	}
}

func trimBOM(s string) string { return strings.TrimPrefix(s, bom) }

var bom = string(rune(0xFEFF)) // the UTF-8 byte order mark

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
