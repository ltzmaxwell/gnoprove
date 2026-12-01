package grc20

// Hand-written VM evidence for the claims on the page: after every exported
// call the ledger invariant holds, Mint and Burn move the total by amount,
// and Transfer moves amount and touches no other account.

import (
	"testing"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/testutils/v0"
)

var (
	alice = testutils.TestAddress("alice")
	bob   = testutils.TestAddress("bob")
	carol = testutils.TestAddress("carol")
)

func newLedger() *PrivateLedger { return &PrivateLedger{balances: *avl.NewTree()} }

// totalOf is total(balances) read off the real tree.
func totalOf(led *PrivateLedger) int64 {
	var s int64
	led.balances.Iterate("", "", func(_ string, v any) bool { s += v.(int64); return false })
	return s
}

func checkInvariant(t *testing.T, led *PrivateLedger) {
	if got := totalOf(led); got != led.totalSupply {
		t.Fatalf("totalSupply %d != total(balances) %d", led.totalSupply, got)
	}
	led.balances.Iterate("", "", func(k string, v any) bool {
		b := v.(int64)
		if b < 0 || b > led.totalSupply {
			t.Fatalf("balance %d of %s outside [0, %d]", b, k, led.totalSupply)
		}
		return false
	})
}

func TestMintKeepsInvariant(t *testing.T) {
	led := newLedger()
	if err := led.Mint(alice, 7); err != nil {
		t.Fatal(err)
	}
	if led.totalSupply != 7 || led.balanceOf(alice) != 7 {
		t.Fatalf("Mint(7): supply %d balance %d", led.totalSupply, led.balanceOf(alice))
	}
	checkInvariant(t, led)
}

func TestBurnKeepsInvariant(t *testing.T) {
	led := newLedger()
	if err := led.Mint(alice, 7); err != nil {
		t.Fatal(err)
	}
	if err := led.Burn(alice, 3); err != nil {
		t.Fatal(err)
	}
	if led.totalSupply != 4 || led.balanceOf(alice) != 4 {
		t.Fatalf("Burn(3): supply %d balance %d", led.totalSupply, led.balanceOf(alice))
	}
	checkInvariant(t, led)
}

func TestTransferContractAndFrame(t *testing.T) {
	led := newLedger()
	if err := led.Mint(alice, 10); err != nil {
		t.Fatal(err)
	}
	if err := led.Mint(carol, 2); err != nil {
		t.Fatal(err)
	}
	if err := led.Transfer(alice, bob, 4); err != nil {
		t.Fatal(err)
	}
	if led.balanceOf(alice) != 6 || led.balanceOf(bob) != 4 || led.balanceOf(carol) != 2 {
		t.Fatalf("Transfer(4): alice %d bob %d carol %d", led.balanceOf(alice), led.balanceOf(bob), led.balanceOf(carol))
	}
	if led.totalSupply != 12 {
		t.Fatalf("Transfer changed the total: %d", led.totalSupply)
	}
	checkInvariant(t, led)
}

func TestTransferFailureChangesNothing(t *testing.T) {
	led := newLedger()
	if err := led.Mint(alice, 5); err != nil {
		t.Fatal(err)
	}
	if err := led.Transfer(alice, bob, 6); err == nil {
		t.Fatal("Transfer(alice,bob,6) with alice holding 5 returned nil")
	}
	if led.balanceOf(alice) != 5 || led.balanceOf(bob) != 0 || led.totalSupply != 5 {
		t.Fatalf("failed Transfer moved money: alice %d bob %d supply %d", led.balanceOf(alice), led.balanceOf(bob), led.totalSupply)
	}
	checkInvariant(t, led)
}

func TestInvariantAfterEveryExport(t *testing.T) {
	led := newLedger()
	if err := led.Approve(alice, bob, 5); err != nil {
		t.Fatal(err)
	}
	checkInvariant(t, led)
	if err := led.SpendAllowance(alice, bob, 2); err != nil {
		t.Fatal(err)
	}
	checkInvariant(t, led)
	if err := led.Mint(alice, 9); err != nil {
		t.Fatal(err)
	}
	if err := led.TransferFrom(alice, bob, carol, 3); err != nil {
		t.Fatal(err)
	}
	checkInvariant(t, led)
	if err := led.Transfer(alice, bob, 1); err != nil {
		t.Fatal(err)
	}
	checkInvariant(t, led)
	if err := led.Burn(alice, 2); err != nil {
		t.Fatal(err)
	}
	checkInvariant(t, led)
}
