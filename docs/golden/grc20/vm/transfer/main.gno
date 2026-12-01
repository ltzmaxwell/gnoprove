package grc20

// The same program, run against grc20.gno and broken_transfer.gno: the good
// code refuses the overdraft, the twin reports success and moves nothing.

import (
	"testing"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/testutils/v0"
)

func TestTransferRefusesOverdraft(t *testing.T) {
	alice := testutils.TestAddress("alice")
	bob := testutils.TestAddress("bob")
	led := &PrivateLedger{balances: *avl.NewTree()}
	if err := led.Mint(alice, 5); err != nil {
		t.Fatal(err)
	}
	err := led.Transfer(alice, bob, 10)
	if err == nil {
		t.Fatalf("Transfer(alice,bob,10) returned nil with alice holding 5")
	}
	if led.balanceOf(alice) != 5 || led.balanceOf(bob) != 0 {
		t.Fatalf("failed Transfer moved money: alice %d bob %d", led.balanceOf(alice), led.balanceOf(bob))
	}
}
