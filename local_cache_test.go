package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLocalVerdictKeyNamesTheSolver: a native verdict is cached, under the Z3
// that really ran and not under the container's.
func TestLocalVerdictKeyNamesTheSolver(t *testing.T) {
	dir := t.TempDir()
	jar := filepath.Join(dir, "silicon.jar")
	if err := os.WriteFile(jar, []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOPROVE_SILICON_JAR", jar)
	defer func(l bool, b string) { localSolver, backend = l, b }(localSolver, backend)
	localSolver, backend = true, "silicon"
	keys := map[string]string{}
	for _, name := range []string{"z3-a", "z3-b"} {
		exe := filepath.Join(dir, name)
		if err := os.WriteFile(exe, []byte(name), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GNOPROVE_HOST_Z3", exe)
		in, ok := verdictKeyFor(backend, backendImage(), []byte("method m()\n"), "", nil)
		if !ok {
			t.Fatalf("%s: a native verdict is not cached", name)
		}
		if old := keys[in.key]; old != "" {
			t.Errorf("%s and %s share a key", old, name)
		}
		keys[in.key] = name
	}
}
