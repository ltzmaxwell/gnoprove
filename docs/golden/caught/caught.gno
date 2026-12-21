package main

import "gno.land/p/nt/avl/v0"

// An escrow: each open deposit is a positive balance under its id in
// deposits, and held is what the escrow owes. A self-contained example
// realm: these three entry points are the whole of it.
//
// @ use "avl/ledger"

// @ invariant deposits != nil && held == sum(deposits) && 0 <= held && held <= 9223372036854775807
var deposits *avl.Tree = avl.NewTree()
var held int

// Deposit opens a deposit of amount for id. A non-positive amount or one
// that would overflow the total panics; the contracts describe only the
// good path, and the panic paths prove nothing about the state.
// @ ensures amount > 0 && amount <= 9223372036854775807 - old(held)
// @ ensures held == old(held) + amount
// @ ensures bal(deposits, id) == old(bal(deposits, id)) + amount
// @ ensures for each k, b in deposits where k != id: b == old(b)
// @ nopanic if amount > 0 && amount <= 9223372036854775807 - held
func Deposit(id string, amount int) {
	if amount <= 0 {
		panic("deposit amount must be positive")
	}
	if amount > 9223372036854775807-held {
		panic("deposit would overflow the escrow total")
	}
	prev := 0
	if v := deposits.Get(id); v != nil {
		prev = int(v.(int64))
	}
	deposits.Set(id, int64(prev+amount))
	held += amount
}

// Release pays back the whole open deposit for id and closes it. An
// unknown or already closed id is a clean no-op: it pays 0.
// @ ensures held == old(held) - old(bal(deposits, id))
// @ ensures bal(deposits, id) == 0
// @ ensures for each k, b in deposits where k != id: b == old(b)
// @ ensures result == old(bal(deposits, id))
// @ nopanic
func Release(id string) int {
	v := deposits.Get(id)
	if v == nil {
		return 0
	}
	amount := int(v.(int64))
	deposits.Set(id, int64(0))
	held -= amount
	return amount
}

// Refund pays back at most the deposited amount: the request is a ceiling.
// A non-positive request panics; an unknown or closed id is a clean no-op.
// @ ensures  requested > 0
// @ ensures  held == old(held) - ite(old(bal(deposits, id)) < requested, old(bal(deposits, id)), requested)
// @ ensures  bal(deposits, id) == old(bal(deposits, id)) - ite(old(bal(deposits, id)) < requested, old(bal(deposits, id)), requested)
// @ ensures  for each k, b in deposits where k != id: b == old(b)
// @ ensures  result == ite(old(bal(deposits, id)) < requested, old(bal(deposits, id)), requested)
// @ nopanic if requested > 0
func Refund(id string, requested int) int {
	if requested <= 0 {
		panic("refund request must be positive")
	}
	v := deposits.Get(id)
	if v == nil {
		return 0
	}
	deposited := int(v.(int64))
	amount := deposited
	if requested < amount {
		amount = requested
	}
	deposits.Set(id, int64(deposited-amount))
	held -= amount
	return amount
}
