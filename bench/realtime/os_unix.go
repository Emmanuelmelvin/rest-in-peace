//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// processRSSBytes returns the resident set size of pid in bytes. It reads
// VmRSS from /proc on Linux and falls back to `ps -o rss=` elsewhere.
func processRSSBytes(pid int) (uint64, error) {
	if data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid)); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if f := strings.Fields(line); len(f) >= 2 && f[0] == "VmRSS:" {
				kb, err := strconv.ParseUint(f[1], 10, 64)
				if err != nil {
					return 0, fmt.Errorf("parse VmRSS %q: %w", f[1], err)
				}
				return kb * 1024, nil
			}
		}
	}
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, fmt.Errorf("ps rss for pid %d: %w", pid, err)
	}
	kb, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ps rss %q: %w", out, err)
	}
	return kb * 1024, nil
}

// raiseFDLimit lifts the soft open-file limit to the hard limit, so this
// process can hold 10,000 client sockets. The server inherits the limit.
func raiseFDLimit() (uint64, error) {
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
		return 0, err
	}
	lim.Cur = lim.Max
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
		return 0, err
	}
	return uint64(lim.Cur), nil
}
