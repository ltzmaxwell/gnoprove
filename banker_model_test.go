package main

import (
	"strings"
	"testing"
)

// TestBanker pins the chain banker model (T124): the banker's own panics are
// emitted at the call sites, with the `// banker: ` note the scorer reads.
func TestBanker(t *testing.T) {
	cases := []struct {
		dir  string
		want string
	}{
		{"c124-previous", "banker: rlm must be the current realm"},
		{"c124-send", "banker: from must be the banker"},
		{"c124-send_bad", "banker: from must be the banker"},
		{"c124-issue", "banker: invalid denom"},
		{"c124-issue_bad", "banker: invalid denom"},
		{"c124-readonly", "banker: invalid denom"},
		{"c124-denom_bad", "banker: invalid denom"},
	}
	for _, c := range cases {
		vpr, tr := realmRun(t, c.dir, "v.gno")
		if len(tr.errs) > 0 {
			t.Errorf("%s: refused: %v", c.dir, tr.errs)
		}
		if !strings.Contains(vpr, c.want) {
			t.Errorf("%s: missing %q", c.dir, c.want)
		}
	}
	if vpr, _ := realmRun(t, "c124-readonly", "v.gno"); strings.Contains(vpr, "banker: rlm must be the current realm") {
		t.Error("NewReadonlyBanker gained a frame check")
	}
}
