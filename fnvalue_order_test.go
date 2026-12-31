package main

import (
	"strings"
	"testing"
)

// TestStubClauseAfterReturns: Viper reads a stub's requires only after its returns.
func TestStubClauseAfterReturns(t *testing.T) {
	got := (&translator{}).fnvalueRequires("method f(fval: Ref, top: Int)\n  returns (r0: Int)\n", map[int][]string{1: {"x"}})
	if r, q := strings.Index(got, "returns ("), strings.Index(got, "requires ("); r < 0 || q < r {
		t.Errorf("requires stands before returns:\n%s", got)
	}
}
