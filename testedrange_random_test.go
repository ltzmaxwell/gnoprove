package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The random programs that count for the tested range are all inside it: one
// outside would be proved "conditional", and its proof would count for nothing.
func TestRandomProgramsInside(t *testing.T) {
	gen := filepath.Join(t.TempDir(), "prog-gen")
	if out, err := exec.Command("go", "build", "-o", gen, "./prog-gen").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for name, args := range map[string][]string{"plain": {"-range"}, "realm": {"-range", "-realm"}, "twists": {"-twists"}, "starts": {"-starts"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			n := "300"
			if name == "twists" {
				n = "9999" // every shape in every place
			}
			args := append([]string{"-write", "-n", n, "-seed", "1", "-out", dir}, args...)
			if out, err := exec.Command(gen, args...).CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "*", "pg.gno"))
			if len(files) < 270 {
				t.Fatalf("%d of 300 programs written", len(files))
			}
			shared := 0
			for _, f := range files {
				out := rangeOf(t, f)
				if (name == "starts" || name == "twists") && len(out) == 1 && (strings.HasPrefix(out[0], outHolders) || strings.HasPrefix(out[0], outNested)) {
					shared++ // `var u = t` is worth a look, and has two holders
					continue
				}
				if len(out) != 0 {
					t.Errorf("%s: %q", f, out)
				}
			}
			if name == "twists" && shared > 85 { // sharedTwists, each in five places
				t.Errorf("%d of %d twists are outside", shared, len(files))
			}
		})
	}
}
