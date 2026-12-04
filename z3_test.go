package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultZ3Dir(t *testing.T) {
	// 1. $GNOPROVE_Z3/bin/z3 takes priority.
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "z3"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOPROVE_Z3", tmp)
	if got := defaultZ3Dir(); got != binDir {
		t.Errorf("defaultZ3Dir() with GNOPROVE_Z3/bin = %q, want %q", got, binDir)
	}

	// 2. $GNOPROVE_Z3/z3 directly also works.
	direct := t.TempDir()
	if err := os.WriteFile(filepath.Join(direct, "z3"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOPROVE_Z3", direct)
	if got := defaultZ3Dir(); got != direct {
		t.Errorf("defaultZ3Dir() with direct GNOPROVE_Z3 = %q, want %q", got, direct)
	}

	// 3. Fallback to ~/.gnoprove/z3/bin/z3 when GNOPROVE_Z3 is unset.
	fakeHome := t.TempDir()
	homeBin := filepath.Join(fakeHome, ".gnoprove", "z3", "bin")
	if err := os.MkdirAll(homeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(homeBin, "z3"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOPROVE_Z3", "")
	t.Setenv("HOME", fakeHome)
	if got := defaultZ3Dir(); got != homeBin {
		t.Errorf("defaultZ3Dir() with HOME fallback = %q, want %q", got, homeBin)
	}

	// 4. Empty string when neither exists.
	emptyHome := t.TempDir()
	t.Setenv("GNOPROVE_Z3", "")
	t.Setenv("HOME", emptyHome)
	if got := defaultZ3Dir(); got != "" {
		t.Errorf("defaultZ3Dir() with no z3 installed = %q, want empty", got)
	}
}
