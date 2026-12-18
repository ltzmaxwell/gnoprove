// The fit used to give bump hits while C_call took nothing, so runC kept
// hits framed across the call and proved it unchanged; bump sets it to 5.
package fitframe

var hits int

/*@
contract C()
@*/

// @ requires cb is C
// @ ensures hits == old(hits)
func runC(cb func()) { cb() }

func bump() { hits = 5 }

func Do() { runC(bump) }
