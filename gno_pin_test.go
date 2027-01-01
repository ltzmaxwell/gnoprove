package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// checkGnoCommitPin verifies that the git checkout at root matches the pinned
// commit in GNO_COMMIT. Non-git checkouts (e.g. extracted release tarballs)
// are allowed through so offline builds do not fail.
func checkGnoCommitPin(root, want string) error {
	root = strings.TrimSpace(root)
	want = strings.TrimSpace(want)
	if root == "" || want == "" {
		return nil
	}
	cmd := exec.Command("git", "-C", root, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		// Not a git repository (or git unavailable): skip pin check.
		return nil
	}
	got := strings.TrimSpace(string(out))
	if got == "" {
		return nil
	}
	if got == want || strings.HasPrefix(got, want) {
		return nil
	}
	return fmt.Errorf("gnoprove test gate: gno checkout at %s is at %s, expected GNO_COMMIT %s (sh scripts/gno-tree.sh DIR makes a checkout of %s for GNOROOT; or GNOPROVE_IGNORE_GNO_COMMIT=1 to bypass)",
		root, got, want, want[:min(12, len(want))])
}

func TestMain(m *testing.M) {
	if os.Getenv("GNOPROVE_IGNORE_GNO_COMMIT") != "1" {
		if raw, err := os.ReadFile("GNO_COMMIT"); err == nil {
			want := strings.TrimSpace(string(raw))
			if err := checkGnoCommitPin(gnoRoot("."), want); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
	}
	limit, err := memCap(os.Getenv("GNOPROVE_TEST_MEM_GB"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	guardMemory(limit, 250*time.Millisecond, overMemory)
	os.Exit(m.Run())
}

func TestCheckGnoCommitPin(t *testing.T) {
	// Non-git directory is allowed gracefully.
	if err := checkGnoCommitPin(t.TempDir(), "7c0d7e340b42a168d7ce96c212f0c4595a712505"); err != nil {
		t.Fatalf("non-git dir unexpectedly rejected: %v", err)
	}
	if err := checkGnoCommitPin("", "7c0d7e340b42a168d7ce96c212f0c4595a712505"); err != nil {
		t.Fatalf("empty root unexpectedly rejected: %v", err)
	}

	// Build a minimal temporary git repo with one commit to test exact match & mismatch.
	repo := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init")
	if err := os.WriteFile(filepath.Join(repo, "README"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README")
	runGit("commit", "-m", "init")
	head := runGit("rev-parse", "HEAD")

	if err := checkGnoCommitPin(repo, head); err != nil {
		t.Fatalf("matching commit rejected: %v", err)
	}
	if err := checkGnoCommitPin(repo, head[:12]); err != nil {
		t.Fatalf("matching prefix rejected: %v", err)
	}
	err := checkGnoCommitPin(repo, "0000000000000000000000000000000000000000")
	if err == nil {
		t.Fatal("mismatched commit was not rejected")
	}
	msg := err.Error()
	if !strings.Contains(msg, head) || !strings.Contains(msg, "GNO_COMMIT") || !strings.Contains(msg, "GNOPROVE_IGNORE_GNO_COMMIT=1") {
		t.Fatalf("unexpected mismatch error: %s", msg)
	}
}
