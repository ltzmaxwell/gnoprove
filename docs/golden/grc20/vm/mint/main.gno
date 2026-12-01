package grc20

// The same program, run against grc20.gno and broken_mint.gno: the good
// code raises the total, the twin credits the balance and leaves it alone.

import (
	"testing"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/testutils/v0"
)

func TestMintAddsToTotal(t *testing.T) {
	alice := testutils.TestAddress("alice")
	led := &PrivateLedger{balances: *avl.NewTree()}
	if err := led.Mint(alice, 10); err != nil {
		t.Fatal(err)
	}
	if led.totalSupply != 10 {
		t.Fatalf("Mint(10) left totalSupply %d, want 10", led.totalSupply)
	}
	if led.balanceOf(alice) != 10 {
		t.Fatalf("Mint(10) left alice's balance %d, want 10", led.balanceOf(alice))
	}
}
