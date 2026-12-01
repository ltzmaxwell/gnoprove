package grc20

// Run against grc20.gno and broken_panicking_transfer.gno: every exported
// method returns on these inputs; the twin's Transfer panics instead.

import (
	"testing"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/testutils/v0"
)

func TestEveryMethodReturns(t *testing.T) {
	alice := testutils.TestAddress("alice")
	bob := testutils.TestAddress("bob")
	led := &PrivateLedger{balances: *avl.NewTree()}
	_ = led.Mint(alice, 5)
	_ = led.Mint(alice, 9223372036854775807) // overflow: an error, not a panic
	_ = led.Approve(alice, bob, 3)
	_ = led.Transfer(alice, bob, 1)
	_ = led.Transfer(alice, bob, 100)
	_ = led.Transfer(alice, "bad", 1)
	_ = led.TransferFrom(alice, bob, bob, 2)
	_ = led.SpendAllowance(alice, bob, 50)
	_ = led.Burn(bob, 3)
	_ = led.Burn(alice, 100)
	if led.balanceOf(alice) != 2 || led.balanceOf(bob) != 0 || led.totalSupply != 2 {
		t.Fatalf("alice %d bob %d total %d", led.balanceOf(alice), led.balanceOf(bob), led.totalSupply)
	}
}
