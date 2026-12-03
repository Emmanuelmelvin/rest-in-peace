package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// connectConcurrency caps how many connections are being opened at once, so
// the listen backlog is not flooded.
const connectConcurrency = 200

// IdleResult is the idle-RSS measurement for one kind of long-lived connection.
type IdleResult struct {
	Kind          string  `json:"kind"` // "sse" or "ws"
	Target        int     `json:"target"`
	Opened        int     `json:"opened"`
	Failed        int     `json:"failed"`
	BaselineBytes uint64  `json:"baseline_rss_bytes"`
	AfterBytes    uint64  `json:"after_rss_bytes"`
	DeltaBytes    uint64  `json:"delta_rss_bytes"`
	BytesPerConn  float64 `json:"bytes_per_conn"`
}

// FanoutResult is the PUBLISH fan-out latency to many SSE subscribers.
type FanoutResult struct {
	Subscribers int           `json:"subscribers"`
	Rounds      int           `json:"rounds"`
	Delivered   int           `json:"delivered"`
	Reached     int           `json:"min_reached"`
	P50         time.Duration `json:"p50_ns"`
	P95         time.Duration `json:"p95_ns"`
	P99         time.Duration `json:"p99_ns"`
	Max         time.Duration `json:"max_ns"`
}

// EchoResult is the WebSocket echo throughput.
type EchoResult struct {
	Conns     int           `json:"conns"`
	Messages  int64         `json:"messages"`
	Duration  time.Duration `json:"duration_ns"`
	PerSecond float64       `json:"messages_per_second"`
}

// percentile returns the nearest-rank p-th percentile of a sorted slice.
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(p/100*float64(len(sorted)) + 0.999999)
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// newSSEClient returns an HTTP/1.1 client with no per-host connection cap.
func newSSEClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		MaxIdleConnsPerHost:   1,
		DisableCompression:    true,
		ResponseHeaderTimeout: 30 * time.Second,
	}}
}

// openSSE opens GET /sse and returns the response once the headers arrive.
func openSSE(ctx context.Context, client *http.Client, baseURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", baseURL+"/sse", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET /sse returned %d", resp.StatusCode)
	}
	return resp, nil
}

// runIdleRSS opens n idle connections of the given kind ("sse" or "ws"),
// waits settle, and compares the server's RSS (from rss) with the value taken
// before any connection opened.
func runIdleRSS(ctx context.Context, baseURL, kind string, n int, rss func() (uint64, error), settle time.Duration) (*IdleResult, error) {
	if kind != "sse" && kind != "ws" {
		return nil, fmt.Errorf("unknown connection kind %q", kind)
	}
	base, err := rss()
	if err != nil {
		return nil, fmt.Errorf("read baseline RSS: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	var closers []func()
	var cmu sync.Mutex
	defer func() {
		cancel()
		for _, c := range closers {
			c()
		}
	}()

	client := newSSEClient()
	var opened, failed atomic.Int64
	var wg sync.WaitGroup
	sem := make(chan struct{}, connectConcurrency)
	for i := 0; i < n; i++ {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			switch kind {
			case "sse":
				resp, err := openSSE(ctx, client, baseURL)
				if err != nil {
					failed.Add(1)
					return
				}
				cmu.Lock()
				closers = append(closers, func() { resp.Body.Close() })
				cmu.Unlock()
				go io.Copy(io.Discard, resp.Body)
			case "ws":
				c, err := dialWS(ctx, baseURL)
				if err != nil {
					failed.Add(1)
					return
				}
				cmu.Lock()
				closers = append(closers, func() { c.Close() })
				cmu.Unlock()
				go c.serve()
			}
			opened.Add(1)
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	select {
	case <-time.After(settle):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	after, err := rss()
	if err != nil {
		return nil, fmt.Errorf("read RSS after connecting: %w", err)
	}
	res := &IdleResult{
		Kind: kind, Target: n, Opened: int(opened.Load()), Failed: int(failed.Load()),
		BaselineBytes: base, AfterBytes: after,
	}
	if after > base {
		res.DeltaBytes = after - base
	}
	if res.Opened > 0 {
		res.BytesPerConn = float64(res.DeltaBytes) / float64(res.Opened)
	}
	return res, nil
}

// runFanout subscribes subs SSE clients, publishes rounds messages through
// POST /publish and records, for every delivery, the time from just before
// the POST to the client reading the event. timeout bounds both the wait for
// every subscriber to be registered and the wait for each round to finish.
func runFanout(ctx context.Context, baseURL string, subs, rounds int, gap, timeout time.Duration) (*FanoutResult, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	client := newSSEClient()
	lat := make([]time.Duration, subs*rounds)
	var latN, delivered atomic.Int64
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()

	var connected atomic.Int64
	var openErr atomic.Value
	sem := make(chan struct{}, connectConcurrency)
	for i := 0; i < subs; i++ {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := openSSE(ctx, client, baseURL)
			<-sem
			if err != nil {
				if ctx.Err() == nil {
					openErr.Store(err)
				}
				return
			}
			defer resp.Body.Close()
			connected.Add(1)
			br := bufio.NewReaderSize(resp.Body, 512)
			for {
				line, err := br.ReadString('\n')
				if err != nil {
					return
				}
				data, ok := strings.CutPrefix(line, "data:")
				if !ok {
					continue
				}
				var m struct {
					T string `json:"t"`
				}
				if json.Unmarshal([]byte(strings.TrimSpace(data)), &m) != nil || m.T == "" || m.T == "0" {
					continue // warm-up or not ours
				}
				sent, err := strconv.ParseInt(m.T, 10, 64)
				if err != nil {
					continue
				}
				d := time.Duration(time.Now().UnixNano() - sent)
				if i := latN.Add(1) - 1; int(i) < len(lat) {
					lat[i] = d
				}
				delivered.Add(1)
			}
		}()
	}

	deadline := time.Now().Add(timeout)
	for connected.Load() < int64(subs) {
		if err, _ := openErr.Load().(error); err != nil {
			return nil, fmt.Errorf("open subscriber: %w", err)
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil, fmt.Errorf("only %d of %d subscribers connected within %s", connected.Load(), subs, timeout)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Warm up until PUBLISH reaches everyone: a subscriber may still be
	// registering after its headers arrive.
	for {
		reached, err := publish(ctx, client, baseURL, "0")
		if err != nil {
			return nil, err
		}
		if reached >= subs {
			break
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("PUBLISH reached %d of %d subscribers within %s", reached, subs, timeout)
		}
		time.Sleep(10 * time.Millisecond)
	}

	minReached := subs
	for r := 1; r <= rounds; r++ {
		reached, err := publish(ctx, client, baseURL, strconv.FormatInt(time.Now().UnixNano(), 10))
		if err != nil {
			return nil, err
		}
		if reached < minReached {
			minReached = reached
		}
		want := int64(r * subs)
		wait := time.Now().Add(timeout)
		for delivered.Load() < want {
			if time.Now().After(wait) || ctx.Err() != nil {
				return nil, fmt.Errorf("round %d: %d of %d events arrived within %s", r, delivered.Load()-int64((r-1)*subs), subs, timeout)
			}
			time.Sleep(time.Millisecond)
		}
		time.Sleep(gap)
	}

	n := int(latN.Load())
	if n > len(lat) {
		n = len(lat)
	}
	got := append([]time.Duration(nil), lat[:n]...)
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	return &FanoutResult{
		Subscribers: subs, Rounds: rounds, Delivered: n, Reached: minReached,
		P50: percentile(got, 50), P95: percentile(got, 95), P99: percentile(got, 99), Max: percentile(got, 100),
	}, nil
}

// publish posts {"t": t} to /publish and returns how many subscribers it reached.
func publish(ctx context.Context, client *http.Client, baseURL, t string) (int, error) {
	body := bytes.NewBufferString(`{"t":"` + t + `"}`)
	req, err := http.NewRequestWithContext(ctx, "POST", baseURL+"/publish", body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("POST /publish: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("POST /publish returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out struct {
		Reached int `json:"reached"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return 0, fmt.Errorf("POST /publish returned %q: %w", b, err)
	}
	return out.Reached, nil
}

// runWSEcho opens conns WebSockets and, for dur, has each send a payloadSize
// byte text message and wait for the echo before sending the next. One
// completed round trip counts as one message.
func runWSEcho(ctx context.Context, baseURL string, conns int, dur time.Duration, payloadSize int) (*EchoResult, error) {
	cs := make([]*wsConn, 0, conns)
	defer func() {
		for _, c := range cs {
			c.Close()
		}
	}()
	for i := 0; i < conns; i++ {
		c, err := dialWS(ctx, baseURL)
		if err != nil {
			return nil, fmt.Errorf("open websocket %d: %w", i, err)
		}
		cs = append(cs, c)
	}

	payload := bytes.Repeat([]byte("e"), payloadSize)
	var total atomic.Int64
	var firstErr atomic.Value
	var wg sync.WaitGroup
	start := time.Now()
	end := start.Add(dur)
	for _, c := range cs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = c.conn.SetDeadline(end.Add(5 * time.Second))
			for time.Now().Before(end) && ctx.Err() == nil {
				if err := writeFrame(c.conn, opText, payload); err != nil {
					firstErr.CompareAndSwap(nil, err)
					return
				}
				for {
					op, p, err := readFrame(c.br)
					if err != nil {
						firstErr.CompareAndSwap(nil, err)
						return
					}
					if op == opPing {
						_ = writeFrame(c.conn, opPong, p)
						continue
					}
					if op == opClose {
						firstErr.CompareAndSwap(nil, errors.New("server closed the connection"))
						return
					}
					if op == opText {
						if len(p) != payloadSize {
							firstErr.CompareAndSwap(nil, fmt.Errorf("echo was %d bytes, sent %d", len(p), payloadSize))
							return
						}
						total.Add(1)
						break
					}
				}
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	if err, _ := firstErr.Load().(error); err != nil && total.Load() == 0 {
		return nil, err
	}
	res := &EchoResult{Conns: conns, Messages: total.Load(), Duration: elapsed}
	res.PerSecond = float64(res.Messages) / elapsed.Seconds()
	return res, nil
}
