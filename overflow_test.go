package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckOverflowTranslation(t *testing.T) {
	dir := t.TempDir()
	src := `package ovf

func Add(a, b int64) int64 {
	return a + b
}

func SubUnsigned(a, b uint64) uint64 {
	return a - b
}

func Neg(a int64) int64 {
	return -a
}

func Div(a, b int64) int64 {
	if b == 0 {
		return 0
	}
	return a / b
}

func Inc(a int64) int64 {
	a++
	return a
}

func Compound(a, b int64) int64 {
	a += b
	return a
}

func Guarded(a, b int64) bool {
	return a < 100 && a+b < 200
}
`
	path := filepath.Join(dir, "ovf.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// Default mode (checkOverflow == false) must emit no overflow asserts.
	prev := checkOverflow
	checkOverflow = false
	defer func() { checkOverflow = prev }()

	vprOff, trOff, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate (off): %v", err)
	}
	if len(trOff.errs) > 0 {
		t.Fatalf("unexpected errors (off): %v", trOff.errs)
	}
	if strings.Contains(vprOff, "// overflow") {
		t.Fatalf("expected no overflow asserts when checkOverflow=false, got:\n%s", vprOff)
	}

	// Enabled mode must emit overflow asserts for +, -, unary -, MinInt/-1, ++, +=, and guarded &&.
	checkOverflow = true
	vprOn, trOn, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate (on): %v", err)
	}
	if len(trOn.errs) > 0 {
		t.Fatalf("unexpected errors (on): %v", trOn.errs)
	}
	if faults := selfCheck(vprOn); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	wants := []string{
		"assert inI64((a + b)) // overflow",
		"assert inU64((a - b)) // overflow",
		"assert inI64((-a)) // overflow",
		"assert (b == -1 ==> inI64(-(a))) // overflow",
		"assert inI64(a_l + 1) // overflow",
		"assert inI64(a_l + (b)) // overflow",
		"assert ((a < 100)) ==> inI64((a + b)) // overflow",
	}
	for _, w := range wants {
		if !strings.Contains(vprOn, w) {
			t.Errorf("missing expected overflow assertion %q in generated Viper:\n%s", w, vprOn)
		}
	}
}

func TestCheckOverflowMapBack(t *testing.T) {
	vpr := "method Add(a: Int, b: Int) returns (res0: Int)\n{\n  assert inI64((a + b)) // overflow\n}\n"
	got := mapBack("[0] Assert might fail. Assertion inI64((a + b)) might not hold. (ovf.vpr@3.3)", "ovf.gno", vpr, map[string]int{"Add": 3})
	if !strings.Contains(got, "(integer overflow/underflow)") {
		t.Fatalf("expected overflow note in mapBack output, got:\n%s", got)
	}
}
