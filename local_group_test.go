//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A run killed on the deadline must take its children with it: Silicon's
// Z3 processes outlived the JVM and ran for hours.
func TestRunGroupKillsChildrenOnTimeout(t *testing.T) {
	t.Setenv("GNOPROVE_TIMEOUT", "1s")
	pidf := filepath.Join(t.TempDir(), "pid")
	r := runGroup("sh", []string{"-c", "sleep 300 & echo $! > " + pidf + "; wait"})
	if !r.timedOut {
		t.Fatalf("not timed out: %+v", r)
	}
	b, err := os.ReadFile(pidf)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	for i := 0; i < 50; i++ {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("child %d still running after the timeout", pid)
}
