package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLineDirectivePastTheEnd: a line number the file does not have is
// refused like any other line directive.
func TestLineDirectivePastTheEnd(t *testing.T) {
	const src = "package p\n\n//line x.gno:99999999\n// @ ensures result == 1\nfunc F() int { return 1 }\n"
	_, tr := readOf(t, map[string]string{"p.gno": src}, "p.gno")
	if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "a line directive") {
		t.Errorf("not refused: %q", got)
	}
}

// TestUnreadPromiseFile: promises in X.spec.gno count only with -spec, so a
// run that leaves the file out names it.
func TestUnreadPromiseFile(t *testing.T) {
	dir := t.TempDir()
	src, spec := filepath.Join(dir, "a.gno"), filepath.Join(dir, "a.spec.gno")
	for _, path := range []string{src, spec} {
		if err := os.WriteFile(path, []byte("package a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := unreadSidecars([]string{src}); !slices.Equal(got, []string{spec}) {
		t.Errorf("not named: %v", got)
	}
	if got := unreadSidecars([]string{src, spec}); len(got) > 0 {
		t.Errorf("read as a package file, yet named: %v", got)
	}
	defer func(was string) { sidecarSpecFlag = was }(sidecarSpecFlag)
	sidecarSpecFlag = spec
	if got := unreadSidecars([]string{src}); len(got) > 0 {
		t.Errorf("given with -spec, yet named: %v", got)
	}
}
