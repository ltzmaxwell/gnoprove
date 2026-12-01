package demo

import "chain"

// chain.Coin is a struct declared in another package and used by value. Its
// ADT is generated from the type, not from any source this file can see.

// @ requires -9223372036854775808 <= c.Amount + n && c.Amount + n <= 9223372036854775807
// @ ensures res.Amount == c.Amount + n
// @ ensures res.Denom == c.Denom
func addAmount(c chain.Coin, n int64) (res chain.Coin) {
	c.Amount = c.Amount + n
	return c
}

// @ ensures res.Denom == d && res.Amount == 0
func emptyCoin(d string) (res chain.Coin) {
	return chain.Coin{Denom: d}
}

// The caller's coin is untouched: it was copied into addAmount.
// @ requires c.Amount <= 9223372036854775807 - 5
// @ ensures res == c.Amount
func addThenRead(c chain.Coin) (res int64) {
	other := addAmount(c, 5)
	_ = other
	return c.Amount
}
