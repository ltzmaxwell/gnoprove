// A realm that latches against re-entry gets its invariant back.
//
// A dynamic call makes the model forget whatever an exported function
// could reach, because the callee can call one. `// @ noreentry`
// names the latch that rules that out -- and the claim is checked,
// not believed: every exported function that may write reachable
// state has to require the latch clear, or the claim is refused.
//
// This is the discipline r/nt/commondao enforces with a panic inside
// enterExecute. Stating it in the contract is what makes it provable
// rather than merely true.
// @ noreentry busy
package guarded

import "gno.land/p/nt/grc20/v0"

var (
	total int64
	busy  bool
)

// The door back in, and it asks for the latch to be clear.
// @ requires !busy
func Credit(amount int64) { total = total + amount }

// Sets the latch, calls out, clears it. Nothing can re-enter while it
// is set, so the total it knew before the call is the total after.
// Its own door too: you cannot start a guarded section while one is
// already running, which is what enterExecute panicking means.
// @ requires !busy
// @ ensures total == old(total)
func Payout(_ int, rlm realm, token grc20.Teller, to address, amount int64) error {
	busy = true
	err := token.Transfer(0, rlm, to, amount)
	busy = false
	return err
}
