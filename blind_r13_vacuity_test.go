package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR13_Part4_VacuityHardening(t *testing.T) {
	t.Run("CRITICAL2_or_before_implies_unfolding_cond_and_let", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "vac_imp.gno")
		src := `package p

/*@
predicate P(k int) {
	k == 0
}
predicate Q() {
	true
}
@*/

// @ requires x == 0 || x != 0 ==> P(1)
// @ ensures !trigger || result == 999
func ExploitOrImp(x int, trigger bool) int {
	if trigger {
		// @ unfold P(1)
		return 0
	}
	return 0
}

// @ requires Q()
// @ requires (unfolding Q() in true) ==> P(1)
// @ ensures !trigger || result == 999
func ExploitUnfoldingCond(trigger bool) int {
	if trigger {
		// @ unfold P(1)
		return 0
	}
	return 0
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
		probeVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		b1 := extractMethodBody(t, probeVpr, "method ExploitOrImp(")
		if !strings.Contains(b1, "if (x == 0 || x != 0)") || !strings.Contains(b1, "unfold acc(P(1))") {
			t.Fatalf("expected ExploitOrImp probe to guard and unfold P(1):\n%s", b1)
		}
		b2 := extractMethodBody(t, probeVpr, "method ExploitUnfoldingCond(")
		if !strings.Contains(b2, "unfold acc(P(1))") {
			t.Fatalf("expected ExploitUnfoldingCond probe to unfold P(1):\n%s", b2)
		}
		// Unfolding-guarded `if (unfolding ...)` must run BEFORE bare `unfold acc(Q())`.
		ifIdx := strings.Index(b2, "if (")
		qIdx := strings.Index(b2, "unfold acc(Q())")
		if ifIdx < 0 || qIdx < 0 || ifIdx > qIdx {
			t.Fatalf("expected unfolding-guarded if before bare unfold acc(Q()):\n%s", b2)
		}

		// Also verify `let` conjunct substitution directly on raw Viper.
		rawVpr := `predicate P(k: Int) { k == 0 }
method ExploitLet()
  requires let a == (1) in P(a)
{
}
`
		rawProbe, _ := vacuityProbe(rawVpr, nil)
		b3 := extractMethodBody(t, rawProbe, "method ExploitLet(")
		if !strings.Contains(b3, "unfold acc(P((1)))") {
			t.Fatalf("expected ExploitLet probe to unfold P((1)):\n%s", b3)
		}
	})

	t.Run("CRITICAL3_branching_recursive_predicate_variable_arg", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "vac_branch.gno")
		src := `package p

/*@
predicate Trap(n int) {
	n != 1 && (n >= 2 ==> (Trap(n - 1) && Trap(n - 1)))
}
@*/

// @ requires n == 3
// @ requires Trap(n)
// @ ensures !trigger || result == 999
func ExploitBranchConstEq(n int, trigger bool) int {
	if trigger {
		// @ unfold Trap(n)
		// @ unfold Trap(n - 1)
		// @ unfold Trap(n - 2)
		return 0
	}
	return 0
}

// @ requires n >= 3 && n <= 4
// @ requires Trap(n)
// @ ensures !trigger || result == 999
func ExploitBranchRange(n int, trigger bool) int {
	if trigger {
		// @ unfold Trap(n)
		// @ unfold Trap(n - 1)
		// @ unfold Trap(n - 2)
		return 0
	}
	return 0
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		probeVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		for _, fn := range []string{"method ExploitBranchConstEq(", "method ExploitBranchRange("} {
			body := extractMethodBody(t, probeVpr, fn)
			if !strings.Contains(body, "unfold acc(Trap(((n) - 1) - 1))") && !strings.Contains(body, "unfold acc(Trap((n - 1) - 1))") {
				t.Fatalf("expected %s probe to unfold Trap past depth 1 to (n - 1) - 1:\n%s", fn, body)
			}
		}
	})

	t.Run("CRITICAL4_entry_vacuity_sized_int_container_bounds", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "vac_sized.gno")
		src := `package p

// @ requires ownsAll(s) && len(s) <= cap(s) && len(s) > 0 && s[0] > 255
// @ ensures !trigger || result == 999
func FakeSliceU8(s []uint8, trigger bool) int {
	if trigger {
		_ = s[0]
		return 0
	}
	return 0
}

// @ requires a[0] > 255
// @ ensures !trigger || result == 999
func FakeArrU8(a [2]uint8, trigger bool) int {
	if trigger {
		_ = a[0]
		return 0
	}
	return 0
}

// @ requires owns(m) && m["k"] > 255
// @ ensures !trigger || result == 999
func FakeMapU8(m map[string]uint8, trigger bool) int {
	if trigger {
		_ = m["k"]
		return 0
	}
	return 0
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
		probeVpr, _ := vacuityProbeWithFacts(vpr, tr.pureEmitted(), tr.vacTypeFacts())
		if faults := selfCheck(probeVpr); len(faults) > 0 {
			t.Fatalf("vacuity probe selfCheck failed: %v\n%s", faults, probeVpr)
		}
		bSlice := extractMethodBody(t, probeVpr, "method FakeSliceU8(")
		if !strings.Contains(bSlice, "inU8(aloc(") {
			t.Fatalf("expected FakeSliceU8 probe to inhale inU8 over slice elements:\n%s", bSlice)
		}
		bArr := extractMethodBody(t, probeVpr, "method FakeArrU8(")
		if !strings.Contains(bArr, "inU8(a[") {
			t.Fatalf("expected FakeArrU8 probe to inhale inU8 over array elements:\n%s", bArr)
		}
		bMap := extractMethodBody(t, probeVpr, "method FakeMapU8(")
		if !strings.Contains(bMap, "inU8(vp_m_") {
			t.Fatalf("expected FakeMapU8 probe to inhale inU8 over map values:\n%s", bMap)
		}
	})
}
