//go:build windows

package main

import "errors"

// The realtime benchmarks read /proc and raise RLIMIT_NOFILE, so they run on
// Linux and macOS. On Windows, build the server and use a Linux host.

func processRSSBytes(pid int) (uint64, error) {
	return 0, errors.New("realtime benchmarks need Linux or macOS to read RSS")
}

func raiseFDLimit() (uint64, error) { return 0, nil }
