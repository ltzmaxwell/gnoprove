package main

import (
	"strings"
	"testing"
)

// TestClosureAuthority keeps the T121 creator pattern: a literal created and
// run by its own realm asserts the captured object's stamp. The foreign
// hand-off it used to pin is refused (T219): peter.F returns a value whose
// body this translation does not walk, so its write cannot be named.
func TestClosureAuthority(t *testing.T) {
	_, tr := realmRun(t, "c121-closureauth", "main.gno")
	wantFuncValueRefusal(t, tr.errs)
	_, tr = realmRun(t, "c121-closureauth_ok", "main.gno")
	wantFuncValueRefusal(t, tr.errs)

	creator := realmText(t, "c121-creator", "main.gno")
	if strings.Contains(creator, "write check:") {
		t.Errorf("creator: no /p/ call, so no closure-authority check:\\n%s", creator)
	}
	creatorAlice := realmText(t, "c121-creator", "alice.gno")
	if !strings.Contains(creatorAlice, "inhale rlm(fval.lit1_env_o) == 1 // captured at creation: the realm's own object") {
		t.Errorf("creator: alice's literal does not inhale the captured own pointer's stamp:\\n%s", creatorAlice)
	}
	if !strings.Contains(creatorAlice, "assert rlm(fval.lit1_env_o) == 1 // write check:") {
		t.Errorf("creator: alice's literal is missing the write check:\\n%s", creatorAlice)
	}

	badAlice := realmText(t, "c121-creator_bad", "alice.gno")
	if strings.Contains(badAlice, "inhale rlm(fval.lit1_env_") {
		t.Errorf("creator_bad: a foreign captured pointer gets no captured-at-creation inhale:\\n%s", badAlice)
	}
	if !strings.Contains(badAlice, "assert rlm(fval.lit1_env_o) == 1 // write check:") {
		t.Errorf("creator_bad: alice's literal is missing the write check:\\n%s", badAlice)
	}
}

// wantFuncValueRefusal: a refusal from T219's sound gate, not some other one.
func wantFuncValueRefusal(t *testing.T, errs []string) {
	t.Helper()
	for _, e := range errs {
		if strings.Contains(e, "is a function value with no static target") {
			return
		}
	}
	t.Errorf("want a function-value refusal, got %v", errs)
}
