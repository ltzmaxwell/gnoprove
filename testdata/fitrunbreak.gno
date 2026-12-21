// runC is private and does not promise the invariant back, yet the caller
// assumed it after the call: Do and Do2 verified with hits = 5000.
// @ invariant hits >= 0 && hits <= 1000
package fitrunbreak

var hits int

/*@
contract C()
@*/

// @ requires cb is C
func runC(cb func()) {
	hits = 5000
	cb()
}

func noop() {}

// @ ensures hits >= 0 && hits <= 1000
func Do() {
	runC(noop)
}

// @ ensures hits >= 0 && hits <= 1000
func Do2() {
	runC(func() {})
}
