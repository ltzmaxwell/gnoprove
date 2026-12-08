package main

import (
	"regexp"
	"strings"
	"testing"
)

// TestFrames pins the frame model (T120): cross(r) is the frame assert, not
// the old contract-less stub, in each of the four c120 fixtures.
func TestFrames(t *testing.T) {
	cases := []struct {
		dir      string
		want     string
		noAssert bool
	}{
		{"c120-ok", "assert frameOf(cur) == top // cross: r must be the topmost crossing frame's cur", false},
		{"c120-stale", "assert frameOf(outerCur) == top1 // cross: r must be the topmost crossing frame's cur", false},
		{"c120-sub", "inhale frameOf(tmp0) == frameOf(cur)", false},
		{"c120-closure", "assert frameOf(fval.lit1_env_cur) == top1 // cross: r must be the topmost crossing frame's cur", false},
		{"c120-thread", "helper(0, cur, top1)", false},
		{"c120-thread_bad", "helper(0, outerCur, top1)", false},
		{"c120-println2", "inhale frameOf(cur) == top", true},
		{"c120-fnvalue_v", "fnvalue_", true},
	}
	for _, c := range cases {
		vpr, tr := realmRun(t, c.dir, "v.gno")
		if len(tr.errs) > 0 {
			t.Errorf("%s: refused: %v", c.dir, tr.errs)
		}
		if !strings.Contains(vpr, c.want) {
			t.Errorf("%s: missing %q", c.dir, c.want)
		}
		if !c.noAssert && !strings.Contains(vpr, "assert frameOf(") {
			t.Errorf("%s: cross(r) is not a frame assert", c.dir)
		}
		if c.dir == "c120-fnvalue_v" && hasRefCtor(vpr) {
			t.Errorf("%s: a function-value argument was hoisted as Ref and assigned a value constructor:\n%s", c.dir, vpr)
		}
	}
}

// hasRefCtor reports a hoisted temporary declared Ref but assigned a value
// constructor, which is exactly the K misalignment this fixture pins (T120).
func hasRefCtor(vpr string) bool {
	re := regexp.MustCompile(`(?m)^\s*var (tmp\d+): Ref$`)
	for _, m := range re.FindAllStringSubmatch(vpr, -1) {
		if regexp.MustCompile(regexp.QuoteMeta(m[1]) + `\s*:=\s*\w+_v_mk\(`).MatchString(vpr) {
			return true
		}
	}
	return false
}

// TestFramesIsCurrent pins the round-5 fix: IsCurrent is a parenthesised
// frame equality, so `!cur.IsCurrent()` negates the whole comparison.
func TestFramesIsCurrent(t *testing.T) {
	vpr, tr := realmRun(t, "c120-iscurrent", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c120-iscurrent: refused: %v", tr.errs)
	}
	if !strings.Contains(vpr, "!(frameOf(cur) == top)") {
		t.Errorf("c120-iscurrent: `!cur.IsCurrent()` is not the parenthesised equality negated:\n%s", vpr)
	}
	if strings.Contains(vpr, "!frameOf(") {
		t.Errorf("c120-iscurrent: `!` still binds to frameOf:\n%s", vpr)
	}
}

// TestFramesClosureEnv pins the round-6 fix: a captured realm that is crossed
// gets a closure-env frame precondition only after ClosureEnv is unfolded, so
// the in-body assert has something to stand on and the bare field read never
// appears as a requires.
func TestFramesClosureEnv(t *testing.T) {
	vpr, tr := realmRun(t, "c120-closure", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c120-closure: refused: %v", tr.errs)
	}
	if !strings.Contains(vpr, "requires unfolding ClosureEnv(fval) in frameOf(fval.lit1_env_cur) == top1") {
		t.Errorf("c120-closure: the closure-environment frame precondition is not unfolded first:\n%s", vpr)
	}
	if strings.Contains(vpr, "requires frameOf(fval.") {
		t.Errorf("c120-closure: the closure-environment frame precondition reads fval before ClosureEnv is unfolded:\n%s", vpr)
	}
	if !strings.Contains(vpr, "assert frameOf(fval.lit1_env_cur) == top1") {
		t.Errorf("c120-closure: the in-body cross assert is gone:\n%s", vpr)
	}
}

// TestFramesAddrParam pins the round-4 fix: only realm parameters get an
// inferred frame precondition, never address parameters.
func TestFramesAddrParam(t *testing.T) {
	vpr, tr := realmRun(t, "c120-addrparam", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c120-addrparam: refused: %v", tr.errs)
	}
	if !strings.Contains(vpr, "frameOf(rlm_g)") {
		t.Errorf("c120-addrparam: the realm parameter lost its frame precondition:\n%s", vpr)
	}
	if strings.Contains(vpr, "frameOf(a)") {
		t.Errorf("c120-addrparam: the address parameter got a frame precondition:\n%s", vpr)
	}
}

// TestFramesLitParam pins the round-4 fix: a closure literal with a
// realm-typed parameter gets the same inferred frame precondition as a named
// non-crossing function, so its in-body cross assert is discharged.
func TestFramesLitParam(t *testing.T) {
	vpr, tr := realmRun(t, "c120-litparam", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c120-litparam: refused: %v", tr.errs)
	}
	if !strings.Contains(vpr, "requires frameOf(rlm_g) == top") {
		t.Errorf("c120-litparam: the literal lost its inferred frame precondition:\n%s", vpr)
	}
	if !strings.Contains(vpr, "assert frameOf(rlm_g) == top") {
		t.Errorf("c120-litparam: the literal kept no in-body cross assert:\n%s", vpr)
	}
}

// TestFramesPrintln pins the round-2 fix: a call inside println is still
// translated for its effects, so its precondition stays visible.
func TestFramesPrintln(t *testing.T) {
	vpr, tr := realmRun(t, "c120-println", "v.gno")
	if len(tr.errs) > 0 {
		t.Errorf("c120-println: refused: %v", tr.errs)
	}
	if !strings.Contains(vpr, "needPos(0, top1)") {
		t.Errorf("c120-println: the call inside println was dropped:\n%s", vpr)
	}
	if !strings.Contains(vpr, "requires n > 0") {
		t.Errorf("c120-println: needPos's precondition is missing:\n%s", vpr)
	}
}
