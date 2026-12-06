package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParenthesizedQuantifierInSpec(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "p.gno")
	src := `package p

// @ pure
func id(k int) int { return k }

// @ requires n >= 0
// @ ensures  n > 0 ==> (forall k int :: {id(k)} k >= 0 ==> id(k) + n > 0)
func Check(n int) bool {
	return n > 0
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	if !strings.Contains(vpr, "forall k: Int ::") {
		t.Errorf("expected translated forall quantifier in Viper output:\n%s", vpr)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
}

func TestCopyFromStringTranslatesCleanly(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "p.gno")
	src := `package p

// @ preserves ownsAll(dst)
// @ ensures   result >= 0 && result <= len(dst) && result <= len(s)
func Fill(dst []byte, s string) int {
	return copy(dst, s)
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	if !strings.Contains(vpr, "method copyFromStr(d: Ref, s: Seq[Int])") {
		t.Errorf("expected copyFromStr helper in Viper output:\n%s", vpr)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
}
