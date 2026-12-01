// The same wallet with the latch undeclared: pay must forget the total.
// Expected to fail: Postcondition of Wallet_pay might not hold.
package wallet

import "gno.land/p/nt/grc20/v0"

var executing bool

type Wallet struct {
	total int64
}

// The latched entry point: clear on entry, clear on the way out.
// @ requires !executing && acc(v.total)
// @ ensures  !executing && acc(v.total) && v.total == n
func (v *Wallet) Execute(_ int, rlm realm, token grc20.Teller, to address, n int64) error {
	return v.pay(0, rlm, token, to, n)
}

// Raises the latch around the transfer; the token may call back in,
// but every door that writes the total asks for the latch clear.
// @ requires !executing && acc(w.total)
// @ ensures  !executing && acc(w.total) && w.total == n
func (w *Wallet) pay(_ int, rlm realm, token grc20.Teller, to address, n int64) error {
	executing = true
	w.total = n
	err := token.Transfer(0, rlm, to, n)
	executing = false
	return err
}

// Another writer of the total, the door the transfer may come back through.
// @ requires !executing && acc(v.total)
// @ ensures  !executing && acc(v.total) && v.total == n
func (v *Wallet) Deposit(n int64) {
	v.total = n
}
