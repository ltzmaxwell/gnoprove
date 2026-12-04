package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runRealmsCapture writes files into a fresh dir, runs runRealms over it and
// returns rc and stdout.
func runRealmsCapture(t *testing.T, files map[string]string, verify, vacuity bool) (int, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping live Docker Silicon test in -short mode")
	}
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("docker or the " + image + " image is not available")
	}
	dir, outDir := t.TempDir(), t.TempDir()
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Create(filepath.Join(outDir, "stdout.txt"))
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = f
	rc := runRealms(dir, outDir, "", verify, vacuity, false)
	os.Stdout = saved
	f.Close()
	out, _ := os.ReadFile(f.Name())
	return rc, string(out)
}

const reexamChal3 = `// PKGPATH: gno.land/r/gnoprove/chal3
package chal3

// @ requires x > 0
// @ nopanic if x > 0 && x < 0
// @ ensures result == 7
func F(x int) (result int) {
	panic("boom")
}
`

const reexamHealthy = `// PKGPATH: gno.land/r/gnoprove/healthy
package healthy

// @ requires x > 0
// @ nopanic if x > 0
// @ ensures result == x
func G(x int) (result int) {
	return x
}
`

// The challenger witness: VM panics ("boom"), so no verified line, rc != 0.
func TestReexamRealmsChal3Gated(t *testing.T) {
	rc, out := runRealmsCapture(t, map[string]string{"r.gno": reexamChal3}, true, true)
	if rc == 0 || strings.Contains(out, "verified") {
		t.Errorf("chal3 under -realms -verify -vacuity: rc=%d\n%s", rc, out)
	}
	t.Logf("rc=%d\n%s", rc, out)
}

// A healthy realm still verifies under -realms -verify -vacuity.
func TestReexamRealmsHealthyVerifies(t *testing.T) {
	rc, out := runRealmsCapture(t, map[string]string{"h.gno": reexamHealthy}, true, true)
	if rc != 0 || !strings.Contains(out, "verified 1 functions") {
		t.Errorf("healthy realm: rc=%d\n%s", rc, out)
	}
	t.Logf("rc=%d\n%s", rc, out)
}

// Bad and healthy realms in one directory: the bad one is not verified and
// the run fails; the healthy one still verifies.
func TestReexamRealmsMixedDir(t *testing.T) {
	rc, out := runRealmsCapture(t, map[string]string{"a.gno": reexamChal3, "b.gno": reexamHealthy}, true, true)
	if rc == 0 || strings.Count(out, "verified 1 functions") != 1 {
		t.Errorf("mixed dir: rc=%d\n%s", rc, out)
	}
	t.Logf("rc=%d\n%s", rc, out)
}

// Always panics, no nopanic clause at all; VM panics on every call.
func TestReexamRealmsPanicNoClause(t *testing.T) {
	src := `// PKGPATH: gno.land/r/gnoprove/nc
package nc

// @ ensures result == 7
func F() (result int) {
	panic("boom")
}
`
	rc, out := runRealmsCapture(t, map[string]string{"r.gno": src}, true, true)
	t.Logf("rc=%d\n%s", rc, out)
	if rc == 0 && strings.Contains(out, "verified") && !strings.Contains(out, "NOPANIC") {
		t.Errorf("always-panicking F reported verified with no panic notice: rc=%d", rc)
	}
}

// Vacuous nopanic if on a method with a receiver; VM panics.
func TestReexamRealmsMethodVacuousNpif(t *testing.T) {
	src := `// PKGPATH: gno.land/r/gnoprove/vh
package vh

type T struct{ n int }

// @ requires t != nil
// @ nopanic if t != nil && t == nil
// @ ensures result == 7
func (t *T) M() (result int) {
	panic("boom")
}
`
	rc, out := runRealmsCapture(t, map[string]string{"r.gno": src}, true, true)
	t.Logf("rc=%d\n%s", rc, out)
	if rc == 0 || strings.Contains(out, "verified") {
		t.Errorf("vacuous nopanic if via helper/method verified: rc=%d", rc)
	}
}

// Unsatisfiable requires in a realm (entry vacuity).
func TestReexamRealmsRequiresFalse(t *testing.T) {
	src := `// PKGPATH: gno.land/r/gnoprove/rf
package rf

// @ requires x > 0 && x < 0
// @ ensures result == 7
func F(x int) (result int) {
	return 3
}
`
	rc, out := runRealmsCapture(t, map[string]string{"r.gno": src}, true, true)
	t.Logf("rc=%d\n%s", rc, out)
	if rc == 0 || strings.Contains(out, "verified") {
		t.Errorf("requires-false realm verified: rc=%d", rc)
	}
}
