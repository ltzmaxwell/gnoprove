package main

import (
	"errors"
	"os"
	"testing"
	"time"
)

// A VM run that outgrows the limit is stopped, and named as such.
func TestMemoryLimit(t *testing.T) {
	if os.Getenv("PROG_GEN_HOG") != "" {
		for s := "x"; time.Since(started) < 20*time.Second; time.Sleep(10 * time.Millisecond) {
			s += s[:min(len(s), 10<<20)]
		}
		return
	}
	bin, limit := *gnoBin, memoryLimit
	defer func() { *gnoBin, memoryLimit = bin, limit }()
	*gnoBin, memoryLimit = os.Args[0], 200<<10
	t.Setenv("PROG_GEN_HOG", "1")
	if out, err := run(time.Minute, t.TempDir(), *gnoBin, "-test.run", "^TestMemoryLimit$"); !errors.Is(err, errMemory) {
		t.Errorf("not stopped for its memory: %v %s", err, out)
	}
}

var started = time.Now()
