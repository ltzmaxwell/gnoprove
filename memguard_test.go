package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"testing"
	"time"
)

// testMemCapGB ends a test run that passes it: two unbounded corpus sweeps
// took a 24 GB laptop down. GNOPROVE_TEST_MEM_GB overrides it; 0 turns it off.
const testMemCapGB = 5

// memCap reads the cap in bytes from the variable's value.
func memCap(env string) (uint64, error) {
	if env == "" {
		return testMemCapGB << 30, nil
	}
	gb, err := strconv.ParseUint(env, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("GNOPROVE_TEST_MEM_GB=%q is not a whole number of GB", env)
	}
	return gb << 30, nil
}

// memInUse is what the Go runtime holds from the system, compressed or not.
func memInUse() uint64 {
	s := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(s)
	return s[0].Value.Uint64() - s[1].Value.Uint64()
}

// guardMemory makes the collector work harder from three fifths of the cap,
// and calls over once the process is past it.
func guardMemory(limit uint64, every time.Duration, over func(used uint64)) {
	if limit == 0 {
		return
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(int64(limit / 5 * 3))
	}
	go func() {
		for range time.Tick(every) {
			if used := memInUse(); used > limit {
				over(used)
				return
			}
		}
	}()
}

func overMemory(used uint64) {
	fmt.Fprintf(os.Stderr, "gnoprove test gate: this run holds %d MB, past its cap (GNOPROVE_TEST_MEM_GB, default %d). Something keeps every translation alive, or split the run with -run.\n", used>>20, testMemCapGB)
	os.Exit(1)
}

func TestMemCap(t *testing.T) {
	for env, want := range map[string]uint64{"": testMemCapGB << 30, "8": 8 << 30, "0": 0} {
		if got, err := memCap(env); err != nil || got != want {
			t.Errorf("memCap(%q) = %d, %v, want %d", env, got, err, want)
		}
	}
	for _, env := range []string{"5GB", "-1"} {
		if _, err := memCap(env); err == nil {
			t.Errorf("memCap(%q) was accepted", env)
		}
	}
}

// TestGuardMemoryFires: a run past its cap is ended, and 0 turns the guard off.
func TestGuardMemoryFires(t *testing.T) {
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(-1))
	fired := make(chan uint64, 1)
	guardMemory(0, time.Millisecond, func(used uint64) { fired <- used })
	select {
	case <-fired:
		t.Fatal("the guard fired while turned off")
	case <-time.After(50 * time.Millisecond):
	}
	guardMemory(1<<20, time.Millisecond, func(used uint64) { fired <- used })
	select {
	case used := <-fired:
		if used <= 1<<20 {
			t.Errorf("fired at %d bytes, under its cap", used)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the guard never fired")
	}
}
