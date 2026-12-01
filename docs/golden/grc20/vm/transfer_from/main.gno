package grc20

// Run against grc20.gno and the TransferFrom twins: inside the stated
// conditions it moves and spends, outside it returns an error, and a nil
// ledger panics (no nopanic claim is made on this page).

import (
	"testing"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/testutils/v0"
)

func newLedger() *PrivateLedger { return &PrivateLedger{balances: *avl.NewTree()} }

func totalOf(led *PrivateLedger) int64 {
	var s int64
	led.balances.Iterate("", "", func(_ string, v any) bool { s += v.(int64); return false })
	return s
}

// approved mints 5 to alice and approves 5 to spender.
func approved(t *testing.T) (*PrivateLedger, address, address, address) {
	t.Helper()
	alice := testutils.TestAddress("alice")
	bob := testutils.TestAddress("bob")
	spender := testutils.TestAddress("spender")
	led := newLedger()
	if err := led.Mint(alice, 5); err != nil {
		t.Fatal(err)
	}
	if err := led.Approve(alice, spender, 5); err != nil {
		t.Fatal(err)
	}
	return led, alice, bob, spender
}

func TestTransferFromMovesAmount(t *testing.T) {
	led, alice, bob, spender := approved(t)
	if err := led.TransferFrom(alice, spender, bob, 3); err != nil {
		t.Fatal(err)
	}
	if led.balanceOf(alice) != 2 || led.balanceOf(bob) != 3 {
		t.Fatalf("TransferFrom(3): alice %d bob %d", led.balanceOf(alice), led.balanceOf(bob))
	}
}

func TestTransferFromSpendsAllowance(t *testing.T) {
	led, alice, bob, spender := approved(t)
	if err := led.TransferFrom(alice, spender, bob, 3); err != nil {
		t.Fatal(err)
	}
	if led.allowance(alice, spender) != 2 {
		t.Fatalf("TransferFrom(3) spent %d of an allowance of 5", 5-led.allowance(alice, spender))
	}
}

func TestTransferFromTouchesNothingElse(t *testing.T) {
	led, alice, bob, spender := approved(t)
	if err := led.TransferFrom(alice, spender, bob, 3); err != nil {
		t.Fatal(err)
	}
	if led.allowance(bob, spender) != 0 {
		t.Fatalf("TransferFrom touched another allowance: %d", led.allowance(bob, spender))
	}
	if totalOf(led) != led.totalSupply {
		t.Fatalf("TransferFrom changed the total: sum %d supply %d", totalOf(led), led.totalSupply)
	}
}

func TestTransferFromRefusesInsufficientAllowance(t *testing.T) {
	alice := testutils.TestAddress("alice")
	bob := testutils.TestAddress("bob")
	spender := testutils.TestAddress("spender")
	led := newLedger()
	if err := led.Mint(alice, 5); err != nil {
		t.Fatal(err)
	}
	if err := led.Approve(alice, spender, 2); err != nil {
		t.Fatal(err)
	}
	if err := led.TransferFrom(alice, spender, bob, 3); err == nil {
		t.Fatalf("TransferFrom(3) returned nil with an allowance of 2")
	}
	if led.balanceOf(alice) != 5 || led.balanceOf(bob) != 0 || led.allowance(alice, spender) != 2 {
		t.Fatalf("failed TransferFrom moved money: alice %d bob %d allowance %d",
			led.balanceOf(alice), led.balanceOf(bob), led.allowance(alice, spender))
	}
}

func TestTransferFromNilLedgerPanics(t *testing.T) {
	var led *PrivateLedger
	defer func() {
		if recover() == nil {
			t.Fatalf("TransferFrom on a nil ledger returned")
		}
	}()
	_ = led.TransferFrom(testutils.TestAddress("alice"), testutils.TestAddress("spender"), testutils.TestAddress("bob"), 1)
}
