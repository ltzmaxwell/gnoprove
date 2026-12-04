package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadsAllSugarAndForIndexLoopFraming(t *testing.T) {
	src := `package p

//@ preserves readsAll(xs)
//@ ensures   result >= 0
func SumIndexed(xs []int64) int64 {
	var total int64 = 0
	//@ invariant 0 <= i && i <= len(xs)
	//@ invariant total >= 0 && total <= 9223372036854775807
	for i := 0; i < len(xs); i++ {
		v := xs[i]
		if v < 0 || v > 9223372036854775807-total {
			panic("bad")
		}
		total += v
	}
	return total
}
`
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected translation errors: %v", tr.errs)
	}
	if !strings.Contains(vpr, "acc(xs.slice_arr, 1/2)") {
		t.Fatalf("readsAll(xs) should expand to 1/2 slice header + elements:\n%s", vpr)
	}
	if !strings.Contains(vpr, ":= perm(xs.slice_arr)") {
		t.Fatalf("indexed for i < len(xs) loop should auto-carry slice framing:\n%s", vpr)
	}
}
