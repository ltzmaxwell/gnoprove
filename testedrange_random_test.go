package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// The random programs that count for the tested range are all inside it: one
// outside would be proved "conditional", and its proof would count for nothing.
func TestRandomProgramsInside(t *testing.T) {
	gen := filepath.Join(t.TempDir(), "prog-gen")
	if out, err := exec.Command("go", "build", "-o", gen, "./prog-gen").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for name, args := range map[string][]string{"plain": {"-range"}, "realm": {"-range", "-realm"}, "twists": {"-twists"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			args := append([]string{"-write", "-n", "300", "-seed", "1", "-out", dir}, args...)
			if out, err := exec.Command(gen, args...).CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "*", "pg.gno"))
			if len(files) < 270 {
				t.Fatalf("%d of 300 programs written", len(files))
			}
			for _, f := range files {
				if out := rangeOf(t, f); len(out) != 0 {
					t.Errorf("%s: %q", f, out)
				}
			}
		})
	}
}
