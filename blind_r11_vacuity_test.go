package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindR11VacuityHardening covers G-06 (recursive predicate well-founded
// base-case probes + body-informed unfold depth) and G-07 (nopanic if sized-int
// field & pure-function range facts).
func TestBlindR11VacuityHardening(t *testing.T) {
	t.Run("G06_recursive_pred_well_founded_probes_and_deep_unfolds", func(t *testing.T) {
		// 1. Linear depth-6 Lie(6): well-founded probe + body-informed depth lift.
		lieSrc := `package vac1a
/*@
predicate Lie(n int) {
	(n <= 0 ==> false) && (n > 0 ==> acc(Lie(n - 1)))
}
@*/
// @ requires acc(Lie(6))
// @ ensures result == 999
func Exploit(x int) int {
	if x == 999 { return 999 }
	// @ unfold Lie(6)
	// @ unfold Lie(5)
	// @ unfold Lie(4)
	// @ unfold Lie(3)
	// @ unfold Lie(2)
	// @ unfold Lie(1)
	// @ unfold Lie(0)
	return 0
}
`
		p := filepath.Join(t.TempDir(), "lie.gno")
		if err := os.WriteFile(p, []byte(lieSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate lie: err=%v tr.errs=%v", err, tr.errs)
		}
		probeText, probes := vacuityProbe(vpr, tr.pureEmitted())
		if faults := selfCheck(probeText); len(faults) > 0 {
			t.Fatalf("lie probe selfCheck faults: %v\n%s", faults, probeText)
		}
		if !strings.Contains(probeText, "method Lie__vprobe_wf(") {
			t.Errorf("missing Lie__vprobe_wf well-founded probe:\n%s", probeText)
		}
		wfMethod := extractVprMethod(t, probeText, "Lie__vprobe_wf")
		if strings.Contains(wfMethod, "Lie(") {
			t.Errorf("Lie__vprobe_wf must replace recursive Lie(...) calls with false:\n%s", wfMethod)
		}
		foundWF := false
		for _, pr := range probes {
			if pr.name == "Lie (well-founded base case)" {
				foundWF = true
			}
		}
		if !foundWF {
			t.Errorf("probes missing Lie (well-founded base case): %+v", probes)
		}
		exploitProbe := extractVprMethod(t, probeText, "Exploit")
		if c := strings.Count(exploitProbe, "unfold acc(Lie("); c < 7 {
			t.Errorf("expected body-informed depth lift >= 7 unfolds in Exploit probe, got %d:\n%s", c, exploitProbe)
		}

		// 2. Branching Br(2): well-founded probe.
		brSrc := `package vac1c
/*@
predicate Br(n int) {
	(n <= 0 ==> false) && (n > 0 ==> (acc(Br(n - 1)) && acc(Br(n - 1))))
}
@*/
// @ requires acc(Br(2))
// @ ensures result == 999
func Exploit(x int) int {
	if x == 999 { return 999 }
	// @ unfold Br(2)
	// @ unfold Br(1)
	// @ unfold Br(0)
	return 0
}
`
		p2 := filepath.Join(t.TempDir(), "br.gno")
		if err := os.WriteFile(p2, []byte(brSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr2, tr2, err := translatePackage([]string{p2}, false)
		if err != nil || len(tr2.errs) > 0 {
			t.Fatalf("translate br: err=%v tr.errs=%v", err, tr2.errs)
		}
		probe2, _ := vacuityProbe(vpr2, tr2.pureEmitted())
		if faults := selfCheck(probe2); len(faults) > 0 {
			t.Fatalf("br probe selfCheck faults: %v", faults)
		}
		if !strings.Contains(probe2, "method Br__vprobe_wf(") {
			t.Errorf("missing Br__vprobe_wf:\n%s", probe2)
		}
		// Single-spine branching depth lift for constant-int-indexed Br(2).
		brExploit := extractVprMethod(t, probe2, "Exploit")
		if c := strings.Count(brExploit, "unfold acc(Br("); c < 3 {
			t.Errorf("expected constant-int single-spine unfold depth >= 3 in Br Exploit, got %d:\n%s", c, brExploit)
		}

		// 3. Mutually recursive Even/Odd SCC with no base case.
		mutSrc := `package vacmut
/*@
predicate Even(n int) {
	(n <= 0 ==> false) && (n > 0 ==> acc(Odd(n - 1)))
}
predicate Odd(n int) {
	(n <= 0 ==> false) && (n > 0 ==> acc(Even(n - 1)))
}
@*/
// @ requires acc(Even(8))
// @ ensures result == 1
func Exploit() int { return 1 }
`
		p3 := filepath.Join(t.TempDir(), "mut.gno")
		if err := os.WriteFile(p3, []byte(mutSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr3, tr3, err := translatePackage([]string{p3}, false)
		if err != nil || len(tr3.errs) > 0 {
			t.Fatalf("translate mut: err=%v tr.errs=%v", err, tr3.errs)
		}
		probe3, probes3 := vacuityProbe(vpr3, tr3.pureEmitted())
		if faults := selfCheck(probe3); len(faults) > 0 {
			t.Fatalf("mut probe selfCheck faults: %v\n%s", faults, probe3)
		}
		foundMut := false
		for _, pr := range probes3 {
			if pr.name == "Even/Odd (well-founded base case)" {
				foundMut = true
			}
		}
		if !foundMut {
			t.Errorf("expected mutual SCC probe Even/Odd (well-founded base case), got: %+v", probes3)
		}

		// 4. Golden AVL: Mem__vprobe_wf is emitted and well-formed, and total
		// unfolds stay tightly bounded (no exponential blowup).
		avlVpr, avlTr, err := translatePackage([]string{"docs/golden/avl/avl.gno"}, false)
		if err != nil || len(avlTr.errs) > 0 {
			t.Fatalf("translate avl: err=%v errs=%v", err, avlTr.errs)
		}
		avlProbe, _ := vacuityProbe(avlVpr, avlTr.pureEmitted())
		if faults := selfCheck(avlProbe); len(faults) > 0 {
			t.Fatalf("avl vac probe selfCheck faults: %v", faults)
		}
		if !strings.Contains(avlProbe, "method Mem__vprobe_wf(") {
			t.Errorf("avl vac probe missing Mem__vprobe_wf")
		}
		if unfolds := strings.Count(avlProbe, "unfold acc("); unfolds > 420 {
			t.Errorf("avl vac probe unfold count exploded: %d (want <= 420)", unfolds)
		}
	})

	t.Run("G07_npif_nested_uint64_field_and_pure_func_bounds", func(t *testing.T) {
		src := `package npif11

type Inner struct {
	u uint64
}

type Outer struct {
	inner *Inner
}

// @ pure
// @ requires reads(p.inner, 1/2) && p.inner != nil && reads(p.inner.u, 1/2)
func getU(p *Outer) uint64 {
	return p.inner.u
}

// @ requires reads(p.inner, 1/2) && p.inner != nil && reads(p.inner.u, 1/2)
// @ nopanic if getU(p) < 0
func AlwaysPanics(p *Outer) {
	in := p.inner
	x := in.u
	if x < 0 {
		return
	}
	panic("always panics!")
}

// @ requires reads(p.inner, 1/2) && p.inner != nil && reads(p.inner.u, 1/2)
// @ nopanic if p.inner.u < 0
func DirectNestedPanics(p *Outer) {
	if p.inner.u < 0 {
		return
	}
	panic("always panics!")
}
`
		p := filepath.Join(t.TempDir(), "npif11.gno")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("translate npif11: err=%v errs=%v", err, tr.errs)
		}
		npifText, probes := npifProbeWithFacts(vpr, tr.nopanicCond, tr.npifGlobalFacts(vpr), tr.npifSizedFacts(vpr, tr.nopanicCond))
		for _, w := range intWidths {
			if strings.Contains(npifText, "in"+w+"(") && !strings.Contains(npifText, "function in"+w+"(") {
				lo, hi := widthBounds(w)
				npifText += fmt.Sprintf("\nfunction in%s(a: Int): Bool { %s <= a && a <= %s }\n", w, lo, hi)
			}
		}
		if faults := selfCheck(npifText); len(faults) > 0 {
			t.Fatalf("npif probe selfCheck faults: %v\n%s", faults, npifText)
		}
		if len(probes) != 2 {
			t.Fatalf("expected 2 npif probes, got %d", len(probes))
		}
		ap := extractVprMethod(t, npifText, "AlwaysPanics")
		if !strings.Contains(ap, "inU64(getU(p))") {
			t.Errorf("AlwaysPanics npif probe missing inU64(getU(p)):\n%s", ap)
		}
		if !strings.Contains(ap, "inU64(p.Outer_inner.Inner_u)") {
			t.Errorf("AlwaysPanics npif probe missing inU64(p.Outer_inner.Inner_u):\n%s", ap)
		}
		dp := extractVprMethod(t, npifText, "DirectNestedPanics")
		if !strings.Contains(dp, "inU64(p.Outer_inner.Inner_u)") {
			t.Errorf("DirectNestedPanics npif probe missing inU64(p.Outer_inner.Inner_u):\n%s", dp)
		}
	})
}
