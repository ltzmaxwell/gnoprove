package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// Prover slots bound how many provers run at once across every gnoprove
// process, so a script may run files in parallel and still never start more
// provers than the machine holds. A slot is a file lock: a process that dies
// gives its slot back.

// proverSlots is the slot count for this run's backend: Docker's VM holds one
// Silicon; the host holds GNOPROVE_SLOTS, by default 2 where there is room
// (one per 8 GB above 8 GB): a machine's other work owns the rest.
func proverSlots() int {
	if v, err := strconv.Atoi(os.Getenv("GNOPROVE_SLOTS")); err == nil && v > 0 {
		return v
	}
	if !localSolver {
		return 1
	}
	n := (int(hostMemBytes()>>30) - 8) / 8
	return max(1, min(n, runtime.NumCPU()/2, 2))
}

// slotPool names the lock files: host and Docker provers do not share memory.
func slotPool() string {
	if localSolver {
		return "local"
	}
	return "docker"
}

func slotDir() string {
	if d := os.Getenv("GNOPROVE_SLOT_DIR"); d != "" {
		return d
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".gnoprove", "slots")
	}
	return filepath.Join(os.TempDir(), "gnoprove-slots")
}

// acquireProverSlot waits for a free slot and returns its index and release.
func acquireProverSlot() (int, func()) {
	n, pool, dir := proverSlots(), slotPool(), slotDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, func() {}
	}
	for {
		for i := 0; i < n; i++ {
			path := filepath.Join(dir, pool+"-"+strconv.Itoa(i)+".lock")
			if release, ok := tryLockFile(path); ok {
				return i, release
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
}
