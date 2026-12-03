package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

func findRepoRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "cmd", "rip", "main.go")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not locate repo root (cmd/rip/main.go) from %s", start)
		}
		dir = parent
	}
}

// buildServer compiles bench/realtime/realtime.bas with rip into outPath.
func buildServer(ctx context.Context, repoRoot, outPath string) error {
	cmd := exec.CommandContext(ctx, "go", "run", "./cmd/rip", "build", "-o", outPath, "bench/realtime/realtime.bas")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("rip build failed: %w\n%s", err, buf.String())
	}
	return nil
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// serverProc is one running copy of the benchmark server.
type serverProc struct {
	cmd    *exec.Cmd
	URL    string
	stderr *bytes.Buffer
}

// startServer runs bin on a free port with RIP_MAX_STREAMS raised, and waits
// for GET /health to return 200.
func startServer(ctx context.Context, bin string, gomaxprocs, maxStreams int) (*serverProc, error) {
	port, err := freePort()
	if err != nil {
		return nil, fmt.Errorf("allocate free port: %w", err)
	}
	cmd := exec.Command(bin)
	env := append(os.Environ(), "PORT="+strconv.Itoa(port), "RIP_MAX_STREAMS="+strconv.Itoa(maxStreams))
	if gomaxprocs > 0 {
		env = append(env, "GOMAXPROCS="+strconv.Itoa(gomaxprocs))
	}
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", bin, err)
	}
	p := &serverProc{cmd: cmd, URL: fmt.Sprintf("http://127.0.0.1:%d", port), stderr: &stderr}

	client := &http.Client{Timeout: 500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		resp, err := client.Get(p.URL + "/health")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return p, nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	p.Stop()
	return nil, fmt.Errorf("server did not answer /health within 15s\nstderr: %s", stderr.String())
}

// RSS returns the server's resident set size in bytes.
func (p *serverProc) RSS() (uint64, error) { return processRSSBytes(p.cmd.Process.Pid) }

func (p *serverProc) Stop() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_, _ = p.cmd.Process.Wait()
	}
}
