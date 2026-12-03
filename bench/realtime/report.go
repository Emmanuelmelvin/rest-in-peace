package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// EnvInfo records where the numbers came from.
type EnvInfo struct {
	GOOS       string `json:"goos"`
	GOARCH     string `json:"goarch"`
	NumCPU     int    `json:"num_cpu"`
	GoMaxProcs int    `json:"server_gomaxprocs"`
	GoVersion  string `json:"go_version"`
}

// Report is everything one run measured. A nil field means that scenario
// was not run.
type Report struct {
	Timestamp time.Time     `json:"timestamp"`
	Env       EnvInfo       `json:"env"`
	SSEIdle   *IdleResult   `json:"sse_idle,omitempty"`
	WSIdle    *IdleResult   `json:"ws_idle,omitempty"`
	Fanout    *FanoutResult `json:"fanout,omitempty"`
	WSEcho    *EchoResult   `json:"ws_echo,omitempty"`
}

// commas formats n with thousands separators: 10000 -> "10,000".
func commas(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func mib(b uint64) string { return fmt.Sprintf("%.2f MiB", float64(b)/(1<<20)) }

func ms(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d)/float64(time.Millisecond)) }

func (r IdleResult) row(label string) string {
	opened := commas(r.Opened)
	if r.Failed > 0 {
		opened += fmt.Sprintf(" (%d failed)", r.Failed)
	}
	return fmt.Sprintf("| %s | %s | %s | %s | %s | %.0f B |", label, opened, mib(r.BaselineBytes), mib(r.AfterBytes), mib(r.DeltaBytes), r.BytesPerConn)
}

// Markdown renders the report as the section published in docs/benchmarks.md.
func (r Report) Markdown() string {
	var b strings.Builder
	e := r.Env
	fmt.Fprintf(&b, "Measured on %s/%s, %d CPUs, server GOMAXPROCS=%d, %s", e.GOOS, e.GOARCH, e.NumCPU, e.GoMaxProcs, e.GoVersion)
	if !r.Timestamp.IsZero() {
		fmt.Fprintf(&b, ", %s", r.Timestamp.UTC().Format("2006-01-02"))
	}
	b.WriteString(". The load generator ran on the same host.\n\n")

	if r.SSEIdle != nil || r.WSIdle != nil {
		b.WriteString("### Idle connections\n\n")
		b.WriteString("| Connections | Opened | RSS before | RSS after | Added | Per connection |\n|---|---|---|---|---|---|\n")
		if r.SSEIdle != nil {
			b.WriteString(r.SSEIdle.row("SSE streams, " + commas(r.SSEIdle.Target)))
			b.WriteString("\n")
		}
		if r.WSIdle != nil {
			b.WriteString(r.WSIdle.row("WebSockets, " + commas(r.WSIdle.Target)))
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	if f := r.Fanout; f != nil {
		b.WriteString("### PUBLISH fan-out\n\n")
		fmt.Fprintf(&b, "One `PUBLISH` to %s SSE subscribers, repeated %d times (%s deliveries). `PUBLISH` reached at least %s subscribers every time. Latency runs from just before the publishing POST to the subscriber reading the event.\n\n",
			commas(f.Subscribers), f.Rounds, commas(f.Delivered), commas(f.Reached))
		b.WriteString("| p50 | p95 | p99 | max |\n|---|---|---|---|\n")
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n\n", ms(f.P50), ms(f.P95), ms(f.P99), ms(f.Max))
	}
	if w := r.WSEcho; w != nil {
		b.WriteString("### WebSocket echo\n\n")
		fmt.Fprintf(&b, "%d connections, each sending one message and waiting for the echo before the next, for %s.\n\n", w.Conns, w.Duration.Round(time.Millisecond))
		b.WriteString("| Echoed messages | Messages/s |\n|---|---|\n")
		fmt.Fprintf(&b, "| %s | %s |\n", commas(int(w.Messages)), commas(int(w.PerSecond)))
	}
	return b.String()
}
