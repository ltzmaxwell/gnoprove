package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR12_Part6_VacuityNestedStructAndBranchPred(t *testing.T) {
	t.Run("VAC1_nested_value_struct_sized_int_hoisted_into_npif_probe", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "vac1g.gno")
		src := `package vac1g

type Inner struct {
	U uint8
}

type Outer struct {
	In Inner
}

// @ pure
func getU(o Outer) int {
	return int(o.In.U)
}

// @ nopanic if getU(o) < 0
// @ ensures result == 999
func AlwaysPanicsNested(o Outer) int {
	_ = o.In.U
	panic("always panics")
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		if !strings.Contains(vpr, "inhale inU8(o.Outer_v_In.Inner_v_U)") {
			t.Fatalf("expected recursive sized-int inhale for nested value struct field:\n%s", vpr)
		}
		probeVpr, _ := npifProbeWithFacts(vpr, tr.nopanicCond, tr.npifGlobalFacts(vpr), tr.npifSizedFacts(vpr, tr.nopanicCond))
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("nopanicCondProbe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		if !strings.Contains(probeVpr, "  inhale inU8(o.Outer_v_In.Inner_v_U)") {
			t.Fatalf("expected npif probe to hoist inU8(o.Outer_v_In.Inner_v_U) without perm guard:\n%s", probeVpr)
		}
		if strings.Contains(probeVpr, "perm(o.Outer_v_In.Inner_v_U)") {
			t.Fatalf("must not wrap ADT destructor chain in perm(...):\n%s", probeVpr)
		}
	})

	t.Run("VAC2_branching_predicate_const_bool_and_right_branch_unfolded", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "vac2c.gno")
		src := `package vac2c

/*@
predicate Br(n int, tag bool) {
	(n > 0 ==> (Br(n - 1, tag) && Br(n - 1, !tag))) && (n == 0 && !tag ==> false)
}
pure func UnsatBr(x int) int
	requires Br(2, true)
	ensures result == 999
{
	unfolding Br(2, true) in (unfolding Br(1, false) in (unfolding Br(0, false) in x))
}
@*/

// @ ensures result == 42
func Anchor() int {
	return 42
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		probeVpr, _ := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuityProbe selfCheck failed: %v", faults)
		}
		// Must unfold Br down to depth 0 including the !tag branch.
		if !strings.Contains(probeVpr, "unfold acc(Br(((2) - 1) - 1, !(") && !strings.Contains(probeVpr, "unfold acc(Br(((2) - 1) - 1, (!(") {
			t.Fatalf("expected vacuityProbe to unfold Br(2, true) through depth 2 including !tag branch:\n%s", probeVpr)
		}
		if !allConstScalarArgs([]string{"2", "true", "strEmpty()"}) {
			t.Fatalf("allConstScalarArgs should accept constant int/bool/string args")
		}
		if allConstScalarArgs([]string{"node", "true"}) {
			t.Fatalf("allConstScalarArgs must reject symbolic/Ref variable args like node")
		}
	})
}
