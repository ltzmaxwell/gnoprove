// What survives a call through an interface.
//
// A static call into another package cannot come back into this one:
// Gno forbids import cycles, so grc20 cannot name anything here. That
// is a theorem, and it is why a proof across `avl.Tree.Set` needs no
// apology.
//
// A grc20.Teller is an interface. It holds whatever realm registered
// the token, and that realm can call Credit below straight back in.
// So the model forgets, at the call site, everything an exported
// function could reach -- and what is left provable is what this file
// shows: whatever the body establishes AFTER the call.
package vault

import "gno.land/p/nt/grc20/v0"

type Vault struct {
	total int64
	paid  int64
}

// Exported, and it writes the state the postconditions below are
// about. This is the way back in.
// @ requires acc(v.total)
// @ ensures  acc(v.total)
func (v *Vault) Credit(amount int64) {
	v.total = v.total + amount
}

// Proved, because the write happens after the call. Whatever the
// callee did to v.total while it was in flight, this is its value by
// the time Drain returns.
// @ requires acc(v.total)
// @ ensures  acc(v.total) && v.total == 0
func (v *Vault) Drain(_ int, rlm realm, token grc20.Teller, to address, amount int64) error {
	err := token.Transfer(0, rlm, to, amount)
	v.total = 0
	return err
}
