package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpecHasPerm(t *testing.T) {
	if specHasPerm(nil) {
		t.Fatal("nil spec should not report perm")
	}
	if specHasPerm([]string{"invariant total >= 0 && total <= 9223372036854775807", "decreases n - i"}) {
		t.Fatal("pure value invariant should not report perm")
	}
	if !specHasPerm([]string{"invariant acc(xs.slice_arr) && total >= 0"}) {
		t.Fatal("acc(...) invariant should report perm")
	}
	if !specHasPerm([]string{"invariant perm(xs.slice_arr) > none"}) {
		t.Fatal("perm(...) invariant should report perm")
	}
}

func TestRangeLoopAutoCarriesSliceFramingOnValueInvariant(t *testing.T) {
	src := `package p

//@ preserves ownsAll(xs)
//@ ensures   result >= 0
func SumValueInv(xs []int64) int64 {
	var total int64 = 0
	//@ invariant total >= 0 && total <= 9223372036854775807
	for _, v := range xs {
		if v < 0 || v > 9223372036854775807-total {
			panic("bad")
		}
		total += v
	}
	return total
}

//@ preserves ownsAll(xs)
//@ ensures   result >= 0
func SumExplicitPermInv(xs []int64) int64 {
	var total int64 = 0
	//@ invariant ownsAll(xs) && len(xs) == old(len(xs)) && len(xs) <= cap(xs)
	//@ invariant total >= 0 && total <= 9223372036854775807
	for _, v := range xs {
		if v < 0 || v > 9223372036854775807-total {
			panic("bad")
		}
		total += v
	}
	return total
}
`
	p := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}

	idxValue := strings.Index(vpr, "method SumValueInv(")
	idxExplicit := strings.Index(vpr, "method SumExplicitPermInv(")
	if idxValue < 0 || idxExplicit < 0 || idxExplicit <= idxValue {
		t.Fatalf("missing translated methods in vpr:\n%s", vpr)
	}
	valueMethod := vpr[idxValue:idxExplicit]
	explicitMethod := vpr[idxExplicit:]

	// Value-only invariant loop must auto-carry slice header/element framing and frozen length.
	if !strings.Contains(valueMethod, "perm(") || !strings.Contains(valueMethod, ".slice_arr") {
		t.Fatalf("SumValueInv should auto-carry slice framing invariants:\n%s", valueMethod)
	}
	if !strings.Contains(valueMethod, "invariant total >= 0 && total <= 9223372036854775807") {
		t.Fatalf("SumValueInv lost user value invariant:\n%s", valueMethod)
	}

	// Explicit permission invariant loop must NOT double-claim via perm(...) snapshot.
	if strings.Contains(explicitMethod, ":= perm(") {
		t.Fatalf("SumExplicitPermInv should not auto-carry perm(...) when user wrote ownsAll:\n%s", explicitMethod)
	}
}
