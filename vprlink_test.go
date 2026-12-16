package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestProverReadsThePrivateCopy: a link beside the input names another file
// inside the container, so the prover must get the bytes that were hashed.
func TestProverReadsThePrivateCopy(t *testing.T) {
	cacheHarness(t)
	repo := t.TempDir()
	for _, d := range []string{"vault", "work"} {
		if err := os.Mkdir(filepath.Join(repo, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real, decoy := "method real() { assert false }\n", "method ok() { assert true }\n"
	for p, s := range map[string]string{"work/good.vpr": real, "vault/good.vpr": decoy} {
		if err := os.WriteFile(filepath.Join(repo, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(repo, "vault", "vault.vpr")
	if err := os.Symlink("../work/good.vpr", link); err != nil {
		t.Fatal(err)
	}
	var seen string
	runProver = func(args []string) siliconResult {
		for i, a := range args {
			if a == "-v" && strings.HasSuffix(args[i+1], ":/work") {
				p := filepath.Join(strings.TrimSuffix(args[i+1], ":/work"), filepath.Base(args[len(args)-1]))
				if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
					t.Errorf("the prover's input is not a plain file: %v", err)
				}
				b, _ := os.ReadFile(p)
				seen = string(b)
			}
		}
		return siliconResult{text: "Silicon found 1 errors.\n"}
	}
	backendRun(link, "")
	if seen != real {
		t.Errorf("the prover read %q, want %q", seen, real)
	}

	if err := writeVpr(link, []byte("x")); err == nil || !strings.Contains(err.Error(), "is a link") {
		t.Errorf("wrote through a link: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(repo, "work", "good.vpr")); string(b) != real {
		t.Errorf("the linked file was overwritten: %q", b)
	}
}
