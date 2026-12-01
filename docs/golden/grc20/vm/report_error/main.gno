package grc20

// The same program, run against grc20.gno and broken_transfer_reports_error.gno:
// the good code reports success, the twin moves the money and reports an error.

import (
	"testing"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/testutils/v0"
)

func TestTransferReportsSuccess(t *testing.T) {
	alice := testutils.TestAddress("alice")
	bob := testutils.TestAddress("bob")
	led := &PrivateLedger{balances: *avl.NewTree()}
	if err := led.Mint(alice, 5); err != nil {
		t.Fatal(err)
	}
	err := led.Transfer(alice, bob, 5)
	if err != nil {
		t.Fatalf("Transfer(alice,bob,5) moved the money but returned %v: alice=%d bob=%d",
			err, led.balanceOf(alice), led.balanceOf(bob))
	}
	if led.balanceOf(alice) != 0 || led.balanceOf(bob) != 5 {
		t.Fatalf("Transfer(alice,bob,5) returned nil but alice=%d bob=%d", led.balanceOf(alice), led.balanceOf(bob))
	}
}
