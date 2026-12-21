//go:build prover

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A reused warm JVM must still report a failure: Silicon's worker threads
// once kept the first request's closed output, so later errors vanished and
// an empty error list read as a pass.
func TestWarmLocalReportsFailureOnReuse(t *testing.T) {
	if defaultSiliconJar() == "" || defaultHostZ3Exe("") == "" {
		t.Skip("no native solver (sh get-solver.sh)")
	}
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("no java")
	}
	dir := t.TempDir()
	t.Setenv("GNOPROVE_WARM_DIR", dir)
	t.Cleanup(func() { stopAllWarmLocal() })
	const slot = 7 // a port no daily run uses
	good := "method m(x: Int) requires x > 0 { assert x > 0 }\n"
	bad := "method m(x: Int) { assert x > 0 }\n"
	for i, src := range []string{good, bad, good, bad, bad} {
		p := filepath.Join(dir, "t.vpr")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		r := runLocalWarm(slot, p, []byte(src), "", "--exhaleMode", "1")
		failed := strings.Contains(r.text+r.stderr, "might not hold")
		if src == bad && (!failed || r.code == 0) {
			t.Fatalf("request %d: a false assertion was not reported (code %d): %s", i, r.code, r.text+r.stderr)
		}
		if src == good && (failed || r.code != 0) {
			t.Fatalf("request %d: a true assertion failed (code %d): %s", i, r.code, r.text+r.stderr)
		}
	}
}
