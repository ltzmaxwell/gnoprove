package main

import (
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
