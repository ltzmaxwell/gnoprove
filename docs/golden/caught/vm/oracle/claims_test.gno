package main

import (
	"testing"

	"gno.land/p/nt/avl/v0"
)

// openOf reads an id's balance from the tree: the VM side of the page's claims.
func openOf(id string) int {
	v := deposits.Get(id)
	if v == nil {
		return 0
	}
	return int(v.(int64))
}

// Claim 1: Deposit adds amount to held and to that id's open deposit.
func TestDepositAddsToHeld(t *testing.T) {
	resetState()
	Deposit("a", 10)
	if held != 10 || openOf("a") != 10 {
		t.Fatalf("after Deposit(a, 10): held = %d, open(a) = %d", held, openOf("a"))
	}
	Deposit("a", 5)
	if held != 15 || openOf("a") != 15 {
		t.Fatalf("after Deposit(a, 5): held = %d, open(a) = %d", held, openOf("a"))
	}
}

// Claim 2: Release pays the open deposit once and closes it.
func TestReleaseClosesDeposit(t *testing.T) {
	resetState()
	Deposit("a", 10)
	if paid := Release("a"); paid != 10 {
		t.Fatalf("first Release(a) paid %d, want 10", paid)
	}
	if paid := Release("a"); paid != 0 {
		t.Fatalf("second Release(a) paid %d, want 0", paid)
	}
	if held != 0 || openOf("a") != 0 {
		t.Fatalf("after two releases: held = %d, open(a) = %d", held, openOf("a"))
	}
}

// Claim 3: Refund pays at most the deposited amount, never the request.
func TestRefundPaysAtMostDeposit(t *testing.T) {
	resetState()
	Deposit("a", 10)
	if paid := Refund("a", 25); paid != 10 {
		t.Fatalf("Refund(a, 25) paid %d, want 10", paid)
	}
	if held != 0 || openOf("a") != 0 {
		t.Fatalf("after over-request: held = %d, open(a) = %d", held, openOf("a"))
	}
	resetState()
	Deposit("a", 10)
	if paid := Refund("a", 4); paid != 4 {
		t.Fatalf("Refund(a, 4) paid %d, want 4", paid)
	}
	if held != 6 || openOf("a") != 6 {
		t.Fatalf("after partial refund: held = %d, open(a) = %d", held, openOf("a"))
	}
}

// Claim 4: Deposit rejects a non-positive amount instead of changing state.
func TestDepositRejectsNegativeAmount(t *testing.T) {
	resetState()
	panicked := false
	func() {
		defer func() { panicked = recover() != nil }()
		Deposit("x", -5)
	}()
	if !panicked {
		t.Fatalf("Deposit(x, -5) did not panic; held = %d, open(x) = %d", held, openOf("x"))
	}
	if held != 0 || openOf("x") != 0 {
		t.Fatalf("after a rejected deposit: held = %d, open(x) = %d", held, openOf("x"))
	}
}

// Claim 5: Deposit refuses an amount that would push held past MaxInt64.
func TestDepositRejectsOverflow(t *testing.T) {
	resetState()
	Deposit("a", 9223372036854775807)
	panicked := false
	func() {
		defer func() { panicked = recover() != nil }()
		Deposit("b", 1)
	}()
	if !panicked {
		t.Fatalf("Deposit(b, 1) did not panic; held = %d", held)
	}
}

// resetState puts the package back to the empty escrow the invariant starts from.
func resetState() {
	deposits = avl.NewTree()
	held = 0
}
