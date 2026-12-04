package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUint256SpeclibTranslation(t *testing.T) {
	dir := t.TempDir()
	src := `package defi

import "gno.land/p/onbloc/uint256/v0"

// @ use "uint256/uint256"

// @ requires acc(U256(a), wildcard) && acc(U256(b), wildcard)
// @ ensures  acc(U256(a), wildcard) && acc(U256(b), wildcard)
// @ ensures  result != nil && acc(U256(result))
// @ ensures  !result2 ==> u256(result) == u256(a) + u256(b)
func SafeAdd(a, b *uint256.Uint) (*uint256.Uint, bool) {
	z := uint256.Zero()
	return z.AddOverflow(a, b)
}

// @ requires acc(U256(a), wildcard) && acc(U256(b), wildcard)
// @ requires !b.IsZero()
// @ ensures  acc(U256(a), wildcard) && acc(U256(b), wildcard)
// @ ensures  result != nil && acc(U256(result))
// @ ensures  u256(result) == u256(a) / u256(b)
func SafeDiv(a, b *uint256.Uint) *uint256.Uint {
	z := uint256.Zero()
	return z.Div(a, b)
}
`
	path := filepath.Join(dir, "defi.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.errs)
	}
	if faults := selfCheck(vpr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	for _, want := range []string{
		"predicate U256(",
		"function u256(",
		"method uint256_Zero()",
		"method uint256_Uint_AddOverflow(",
		"method uint256_Uint_Div(",
	} {
		if !strings.Contains(vpr, want) {
			t.Errorf("missing %q in generated Viper:\n%s", want, vpr)
		}
	}
}

func TestUint256SpeclibOracleChecked(t *testing.T) {
	contracts := shippedContracts("uint256/uint256")
	if len(contracts) == 0 {
		t.Fatal("shippedContracts(uint256/uint256) returned empty")
	}
	for _, c := range contracts {
		if !oracleRuns(c) {
			t.Errorf("uint256/uint256 contract is not covered by oracle/uint256:\n%s", c)
		}
	}
}
