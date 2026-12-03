package rt

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
)

func readAllSSE(t *testing.T, text string, max int) ([]sseEvent, error) {
	t.Helper()
	r := bufio.NewReader(strings.NewReader(text))
	var out []sseEvent
	last := ""
	for {
		ev, err := readSSE(r, max, last)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return out, err
		}
		last = ev.ID
		out = append(out, ev)
	}
}

func TestReadSSE(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []sseEvent
	}{
		{"one event", "data: hi\n\n", []sseEvent{{Event: "message", Data: "hi", Retry: -1}}},
		{"named event with id", "event: tick\nid: 7\ndata: {\"n\":1}\n\n", []sseEvent{{Event: "tick", Data: `{"n":1}`, ID: "7", Retry: -1}}},
		{"multi-line data", "data: a\ndata: b\n\n", []sseEvent{{Event: "message", Data: "a\nb", Retry: -1}}},
		{"no space after colon", "data:x\n\n", []sseEvent{{Event: "message", Data: "x", Retry: -1}}},
		{"only one space dropped", "data:  x\n\n", []sseEvent{{Event: "message", Data: " x", Retry: -1}}},
		{"comments and pings skipped", ": ping\n\n: hi\ndata: x\n\n", []sseEvent{{Event: "message", Data: "x", Retry: -1}}},
		{"CRLF endings", "data: x\r\n\r\n", []sseEvent{{Event: "message", Data: "x", Retry: -1}}},
		{"CR endings", "data: x\r\rdata: y\r\r", []sseEvent{{Event: "message", Data: "x", Retry: -1}, {Event: "message", Data: "y", Retry: -1}}},
		{"no data is not dispatched", "event: lonely\n\ndata: x\n\n", []sseEvent{{Event: "message", Data: "x", Retry: -1}}},
		{"id carries over", "id: 1\ndata: a\n\ndata: b\n\n", []sseEvent{{Event: "message", Data: "a", ID: "1", Retry: -1}, {Event: "message", Data: "b", ID: "1", Retry: -1}}},
		{"id with NUL ignored", "id: a\x00b\ndata: x\n\n", []sseEvent{{Event: "message", Data: "x", Retry: -1}}},
		{"retry", "retry: 3000\ndata: x\n\n", []sseEvent{{Event: "message", Data: "x", Retry: 3000}}},
		{"bad retry ignored", "retry: 3s\ndata: x\n\n", []sseEvent{{Event: "message", Data: "x", Retry: -1}}},
		{"unknown field ignored", "foo: bar\ndata: x\n\n", []sseEvent{{Event: "message", Data: "x", Retry: -1}}},
		{"field without colon", "data\n\n", []sseEvent{{Event: "message", Data: "", Retry: -1}}},
		{"BOM at start", "\xef\xbb\xbfdata: x\n\n", []sseEvent{{Event: "message", Data: "x", Retry: -1}}},
		{"unfinished event dropped", "data: a\n\ndata: b\n", []sseEvent{{Event: "message", Data: "a", Retry: -1}}},
		{"empty stream", "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := readAllSSE(t, c.in, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %d events %+v, want %+v", len(got), got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("event %d = %+v, want %+v", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestReadSSECap(t *testing.T) {
	if _, err := readAllSSE(t, "data: "+strings.Repeat("x", 100)+"\n\n", 50); !errors.Is(err, errSSEItemTooLarge) {
		t.Errorf("long line: err = %v, want errSSEItemTooLarge", err)
	}
	many := strings.Repeat("data: 0123456789\n", 10) + "\n"
	if _, err := readAllSSE(t, many, 50); !errors.Is(err, errSSEItemTooLarge) {
		t.Errorf("long data: err = %v, want errSSEItemTooLarge", err)
	}
}

func TestSSEEventValue(t *testing.T) {
	m := sseEvent{Event: "tick", Data: "1", ID: "9"}.Value()
	for k, want := range map[string]string{"event": "tick", "data": "1", "id": "9"} {
		if got, _ := m.Get(k); got != want {
			t.Errorf("%s = %v, want %q", k, got, want)
		}
	}
}
