// Command realtime benchmarks the realtime built-ins (task 11.9): idle RSS
// per 10,000 SSE streams and per 10,000 WebSockets, PUBLISH fan-out latency
// to 1,000 subscribers, and WebSocket echo messages per second.
//
// It builds bench/realtime/realtime.bas with rip, starts a fresh server for
// each scenario, and prints a Markdown section for docs/benchmarks.md (or
// JSON with -json). Run it from the bench directory:
//
//	go run ./realtime
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func main() {
	var (
		repoFlag   = flag.String("repo", "", "path to the repository root (auto-detected if empty)")
		binFlag    = flag.String("binary", "", "use this prebuilt server binary instead of building realtime.bas")
		scenarios  = flag.String("scenarios", "sse,ws,fanout,echo", "comma-separated scenarios to run")
		sseConns   = flag.Int("sse", 10000, "idle SSE streams to open")
		wsConns    = flag.Int("ws", 10000, "idle WebSockets to open")
		subs       = flag.Int("subs", 1000, "SSE subscribers for the fan-out test")
		rounds     = flag.Int("rounds", 20, "PUBLISH calls in the fan-out test")
		echoConns  = flag.Int("echo-conns", 32, "WebSocket connections in the echo test")
		echoDur    = flag.Duration("echo-d", 5*time.Second, "duration of the echo test")
		echoSize   = flag.Int("echo-size", 32, "echo message size in bytes")
		settle     = flag.Duration("settle", 3*time.Second, "wait after connecting before reading RSS")
		timeout    = flag.Duration("timeout", 30*time.Second, "wait for subscribers and for each fan-out round")
		gomaxprocs = flag.Int("gomaxprocs", 1, "GOMAXPROCS for the server (1 approximates 1 vCPU; 0 = default)")
		jsonOutput = flag.Bool("json", false, "print the report as JSON")
	)
	flag.Parse()

	want := map[string]bool{}
	for _, s := range strings.Split(*scenarios, ",") {
		s = strings.TrimSpace(s)
		switch s {
		case "sse", "ws", "fanout", "echo":
			want[s] = true
		case "":
		default:
			fmt.Fprintf(os.Stderr, "error: unknown scenario %q (want sse, ws, fanout, echo)\n", s)
			os.Exit(2)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := os.Stdout
	if *jsonOutput {
		log = os.Stderr
	}
	report, err := run(ctx, log, want, *repoFlag, *binFlag, runConfig{
		sse: *sseConns, ws: *wsConns, subs: *subs, rounds: *rounds,
		echoConns: *echoConns, echoDur: *echoDur, echoSize: *echoSize,
		settle: *settle, timeout: *timeout, gomaxprocs: *gomaxprocs,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "benchmark failed: %v\n", err)
		os.Exit(1)
	}
	if *jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}
	fmt.Println()
	fmt.Print(report.Markdown())
}

type runConfig struct {
	sse, ws, subs, rounds, echoConns, echoSize, gomaxprocs int
	echoDur, settle, timeout                               time.Duration
}

func run(ctx context.Context, log *os.File, want map[string]bool, repoFlag, binFlag string, cfg runConfig) (*Report, error) {
	bin := binFlag
	if bin == "" {
		repo := repoFlag
		if repo == "" {
			cwd, err := os.Getwd()
			if err != nil {
				return nil, err
			}
			if repo, err = findRepoRoot(cwd); err != nil {
				return nil, err
			}
		}
		dir, err := os.MkdirTemp("", "rip-realtime-bench-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		bin = filepath.Join(dir, "realtime")
		fmt.Fprintln(log, "building bench/realtime/realtime.bas ...")
		if err := buildServer(ctx, repo, bin); err != nil {
			return nil, err
		}
	}

	if lim, err := raiseFDLimit(); err != nil {
		fmt.Fprintf(log, "warning: could not raise the open-file limit: %v\n", err)
	} else if lim > 0 && int(lim) < 2*cfg.sse+100 {
		fmt.Fprintf(log, "warning: open-file limit is %d; 10,000 connections need more (ulimit -n)\n", lim)
	}

	maxStreams := max(cfg.sse, cfg.ws, cfg.subs, cfg.echoConns) + 1000
	report := &Report{
		Timestamp: time.Now(),
		Env: EnvInfo{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, NumCPU: runtime.NumCPU(),
			GoMaxProcs: cfg.gomaxprocs, GoVersion: runtime.Version()},
	}

	// Each scenario gets a fresh server, so one RSS reading is not
	// polluted by the previous scenario's heap.
	with := func(name string, f func(p *serverProc) error) error {
		if !want[name] {
			return nil
		}
		fmt.Fprintf(log, "running %s ...\n", name)
		p, err := startServer(ctx, bin, cfg.gomaxprocs, maxStreams)
		if err != nil {
			return err
		}
		defer p.Stop()
		return f(p)
	}

	if err := with("sse", func(p *serverProc) (err error) {
		report.SSEIdle, err = runIdleRSS(ctx, p.URL, "sse", cfg.sse, p.RSS, cfg.settle)
		return
	}); err != nil {
		return nil, fmt.Errorf("sse: %w", err)
	}
	if err := with("ws", func(p *serverProc) (err error) {
		report.WSIdle, err = runIdleRSS(ctx, p.URL, "ws", cfg.ws, p.RSS, cfg.settle)
		return
	}); err != nil {
		return nil, fmt.Errorf("ws: %w", err)
	}
	if err := with("fanout", func(p *serverProc) (err error) {
		report.Fanout, err = runFanout(ctx, p.URL, cfg.subs, cfg.rounds, 50*time.Millisecond, cfg.timeout)
		return
	}); err != nil {
		return nil, fmt.Errorf("fanout: %w", err)
	}
	if err := with("echo", func(p *serverProc) (err error) {
		report.WSEcho, err = runWSEcho(ctx, p.URL, cfg.echoConns, cfg.echoDur, cfg.echoSize)
		return
	}); err != nil {
		return nil, fmt.Errorf("echo: %w", err)
	}
	return report, nil
}
