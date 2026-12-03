package main

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The tests drive the load generator against small stand-in servers written
// with the standard library, so they need neither the rip compiler nor the
// realtime built-ins. Helper names start with t119bench to stay unique.

// t119benchWSServer upgrades /ws and echoes every text frame, using the same
// framing rules as RFC 6455 (client frames masked, server frames not).
func t119benchWSServer(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	key := r.Header.Get("Sec-WebSocket-Key")
	sum := sha1.Sum([]byte(key + wsGUID))
	hj, ok := w.(http.Hijacker)
	if !ok {
		t.Error("recorder cannot hijack")
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		t.Error(err)
		return
	}
	defer conn.Close()
	fmt.Fprintf(brw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n",
		base64.StdEncoding.EncodeToString(sum[:]))
	if err := brw.Flush(); err != nil {
		return
	}
	for {
		hdr := make([]byte, 2)
		if _, err := io.ReadFull(brw, hdr); err != nil {
			return
		}
		n := int(hdr[1] & 0x7f)
		switch n {
		case 126:
			b := make([]byte, 2)
			if _, err := io.ReadFull(brw, b); err != nil {
				return
			}
			n = int(binary.BigEndian.Uint16(b))
		case 127:
			b := make([]byte, 8)
			if _, err := io.ReadFull(brw, b); err != nil {
				return
			}
			n = int(binary.BigEndian.Uint64(b))
		}
		if hdr[1]&0x80 == 0 {
			t.Error("client frame was not masked")
			return
		}
		mask := make([]byte, 4)
		if _, err := io.ReadFull(brw, mask); err != nil {
			return
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(brw, p); err != nil {
			return
		}
		for i := range p {
			p[i] ^= mask[i%4]
		}
		if hdr[0]&0x0f == opClose {
			return
		}
		out := []byte{0x80 | opText}
		switch {
		case n < 126:
			out = append(out, byte(n))
		case n < 65536:
			out = append(out, 126, byte(n>>8), byte(n))
		default:
			out = append(out, 127)
			out = binary.BigEndian.AppendUint64(out, uint64(n))
		}
		out = append(out, p...)
		if _, err := conn.Write(out); err != nil {
			return
		}
	}
}

// t119benchServe runs a stand-in for realtime.bas: /health, /ws (echo), /sse
// (subscribe) and POST /publish (fan out to every subscriber).
func t119benchServe(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var mu sync.Mutex
	subs := map[chan string]struct{}{}
	var open atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"status":"ok"}`) })
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		open.Add(1)
		t119benchWSServer(t, w, r)
	})
	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		ch := make(chan string, 64)
		mu.Lock()
		subs[ch] = struct{}{}
		mu.Unlock()
		open.Add(1)
		defer func() {
			mu.Lock()
			delete(subs, ch)
			mu.Unlock()
		}()
		for {
			select {
			case <-r.Context().Done():
				return
			case m := <-ch:
				fmt.Fprintf(w, "event: message\ndata: %s\n\n", m)
				w.(http.Flusher).Flush()
			}
		}
	})
	mux.HandleFunc("/publish", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		n := 0
		for ch := range subs {
			select {
			case ch <- string(b):
				n++
			default:
			}
		}
		mu.Unlock()
		fmt.Fprintf(w, `{"reached":%d}`, n)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &open
}

func TestT119benchPercentile(t *testing.T) {
	d := make([]time.Duration, 100)
	for i := range d {
		d[i] = time.Duration(i+1) * time.Millisecond
	}
	for _, tc := range []struct {
		p    float64
		want time.Duration
	}{{50, 50 * time.Millisecond}, {99, 99 * time.Millisecond}, {100, 100 * time.Millisecond}, {0, time.Millisecond}} {
		if got := percentile(d, tc.p); got != tc.want {
			t.Errorf("p%v = %v, want %v", tc.p, got, tc.want)
		}
	}
	if got := percentile(nil, 50); got != 0 {
		t.Errorf("empty percentile = %v, want 0", got)
	}
}

func TestT119benchWSFrameRoundTrip(t *testing.T) {
	for _, size := range []int{0, 5, 125, 126, 70000} {
		a, b := net.Pipe()
		payload := strings.Repeat("x", size)
		go func() {
			defer a.Close()
			_ = writeFrame(a, opText, []byte(payload))
		}()
		// Read the masked client frame back by hand and unmask it.
		br := bufio.NewReader(b)
		hdr := make([]byte, 2)
		if _, err := io.ReadFull(br, hdr); err != nil {
			t.Fatal(err)
		}
		if hdr[1]&0x80 == 0 {
			t.Errorf("size %d: frame is not masked", size)
		}
		n := int(hdr[1] & 0x7f)
		if n == 126 {
			ext := make([]byte, 2)
			io.ReadFull(br, ext)
			n = int(binary.BigEndian.Uint16(ext))
		} else if n == 127 {
			ext := make([]byte, 8)
			io.ReadFull(br, ext)
			n = int(binary.BigEndian.Uint64(ext))
		}
		if n != size {
			t.Errorf("size %d: header says %d", size, n)
		}
		rest := make([]byte, 4+n)
		if _, err := io.ReadFull(br, rest); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < n; i++ {
			rest[4+i] ^= rest[i%4]
		}
		if string(rest[4:]) != payload {
			t.Errorf("size %d: payload changed in transit", size)
		}
		b.Close()
	}
}

func TestT119benchReadFrame(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	go func() {
		defer a.Close()
		a.Write([]byte{0x80 | opText, 3, 'a', 'b', 'c'})
		a.Write([]byte{0x80 | opPing, 0})
		a.Write([]byte{0x80 | opText, 126, 0x01, 0x00})
		a.Write([]byte(strings.Repeat("z", 256)))
	}()
	br := bufio.NewReader(b)
	if op, p, err := readFrame(br); err != nil || op != opText || string(p) != "abc" {
		t.Fatalf("frame 1 = %d %q %v", op, p, err)
	}
	if op, p, err := readFrame(br); err != nil || op != opPing || len(p) != 0 {
		t.Fatalf("frame 2 = %d %q %v", op, p, err)
	}
	if op, p, err := readFrame(br); err != nil || op != opText || len(p) != 256 {
		t.Fatalf("frame 3 = %d %d %v", op, len(p), err)
	}
}

func TestT119benchWSEcho(t *testing.T) {
	srv, _ := t119benchServe(t)
	res, err := runWSEcho(context.Background(), srv.URL, 4, 300*time.Millisecond, 32)
	if err != nil {
		t.Fatal(err)
	}
	if res.Messages == 0 || res.PerSecond <= 0 {
		t.Errorf("no echoes measured: %+v", res)
	}
	if res.Conns != 4 {
		t.Errorf("conns = %d, want 4", res.Conns)
	}
}

func TestT119benchWSHandshakeRejectsBadAccept(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		bufio.NewReader(c).ReadString('\n')
		io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: bogus\r\n\r\n")
		time.Sleep(200 * time.Millisecond)
	}()
	if _, err := dialWS(context.Background(), "http://"+ln.Addr().String()); err == nil {
		t.Fatal("dialWS accepted a wrong Sec-WebSocket-Accept")
	}
}

func TestT119benchIdleRSS(t *testing.T) {
	srv, open := t119benchServe(t)
	var calls int
	rss := func() (uint64, error) {
		calls++
		return uint64(calls) * 1 << 20, nil // 1 MiB, then 2 MiB: delta is 1 MiB
	}
	for _, kind := range []string{"sse", "ws"} {
		open.Store(0)
		res, err := runIdleRSS(context.Background(), srv.URL, kind, 50, rss, 10*time.Millisecond)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if res.Opened != 50 || res.Failed != 0 {
			t.Errorf("%s: opened %d failed %d, want 50/0", kind, res.Opened, res.Failed)
		}
		if res.DeltaBytes != 1<<20 {
			t.Errorf("%s: delta = %d, want %d", kind, res.DeltaBytes, 1<<20)
		}
		if want := float64(1<<20) / 50; res.BytesPerConn != want {
			t.Errorf("%s: bytes/conn = %v, want %v", kind, res.BytesPerConn, want)
		}
		calls = 0
	}
}

func TestT119benchFanout(t *testing.T) {
	srv, _ := t119benchServe(t)
	res, err := runFanout(context.Background(), srv.URL, 40, 5, 20*time.Millisecond, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if res.Subscribers != 40 || res.Rounds != 5 {
		t.Errorf("got %+v", res)
	}
	if res.Delivered != 40*5 {
		t.Errorf("delivered = %d, want %d", res.Delivered, 40*5)
	}
	if res.Reached != 40 {
		t.Errorf("PUBLISH reached %d, want 40", res.Reached)
	}
	if res.P50 <= 0 || res.P99 < res.P50 || res.Max < res.P99 {
		t.Errorf("latencies out of order: %+v", res)
	}
}

func TestT119benchFanoutTimeout(t *testing.T) {
	// A server that accepts /sse but never delivers: the run must fail, not hang.
	mux := http.NewServeMux()
	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("/publish", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"reached":0}`) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	if _, err := runFanout(context.Background(), srv.URL, 3, 1, time.Millisecond, 300*time.Millisecond); err == nil {
		t.Fatal("expected a timeout error")
	}
}

func TestT119benchReportRendering(t *testing.T) {
	r := Report{
		Env:     EnvInfo{GOOS: "linux", GOARCH: "amd64", NumCPU: 2, GoMaxProcs: 1, GoVersion: "go1.26"},
		SSEIdle: &IdleResult{Kind: "sse", Target: 10000, Opened: 10000, BaselineBytes: 10 << 20, AfterBytes: 60 << 20, DeltaBytes: 50 << 20, BytesPerConn: 5242.88},
		WSIdle:  &IdleResult{Kind: "ws", Target: 10000, Opened: 9990, Failed: 10, BaselineBytes: 10 << 20, AfterBytes: 90 << 20, DeltaBytes: 80 << 20, BytesPerConn: 8396.8},
		Fanout:  &FanoutResult{Subscribers: 1000, Rounds: 20, Delivered: 20000, Reached: 1000, P50: 2 * time.Millisecond, P95: 4 * time.Millisecond, P99: 5 * time.Millisecond, Max: 9 * time.Millisecond},
		WSEcho:  &EchoResult{Conns: 32, Messages: 100000, Duration: 5 * time.Second, PerSecond: 20000},
	}
	md := r.Markdown()
	for _, want := range []string{"10,000", "SSE", "WebSocket", "1,000", "20,000", "p99", "linux/amd64", "10 failed"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	b, err := json.Marshal(r)
	if err != nil || !json.Valid(b) {
		t.Errorf("report does not marshal: %v", err)
	}
	// A report with nothing run renders without panicking.
	_ = (Report{}).Markdown()
}

func TestT119benchFormatInt(t *testing.T) {
	for in, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 10000: "10,000", 1234567: "1,234,567"} {
		if got := commas(in); got != want {
			t.Errorf("commas(%d) = %q, want %q", in, got, want)
		}
	}
	_ = strconv.Itoa
}
