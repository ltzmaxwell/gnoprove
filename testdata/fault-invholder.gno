// A U held in a struct global: BoxBreak writes it and owes nothing, while
// Get assumes the invariant, so the invariant is refused by name.
// @ invariant U(u): u.k >= 0
package p

type U struct{ k int }

// @ ensures res0 >= 0
func (u *U) Get() int { return u.k }

type Box struct{ u *U }

var box Box

// @ ensures acc(res0.k)
func NewU() *U {
	u := &U{k: 1}
	box.u = u
	return u
}

// @ requires box.u != nil ==> acc(box.u.k)
// @ ensures  box.u != nil ==> acc(box.u.k)
func BoxBreak() {
	if box.u != nil {
		box.u.k = -1
	}
}
