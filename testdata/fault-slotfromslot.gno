package faultslotfromslot

// A slot takes a value meeting its own contract. Another slot, or a
// parameter, bound to a different contract is refused by name, even when
// the shapes agree: nothing proves one contract implies the other.

/*@
contract Inc(a int) int
  requires a >= 0
  ensures  result > a

contract Any(a int) int
  requires true
  ensures  true
@*/

type incBox struct {
	// @ slot Inc
	cb func(int) int
}

type anyBox struct {
	// @ slot Any
	cb func(int) int
}

// @ requires acc(s.cb) && acc(t.cb)
// @ ensures  acc(s.cb) && acc(t.cb)
func fromSlot(s *incBox, t *anyBox) {
	s.cb = t.cb
}

// @ requires cb is Any
// @ requires acc(s.cb)
// @ ensures  acc(s.cb)
func fromParam(s *incBox, cb func(int) int) {
	s.cb = cb
}

// The same contract: accepted.
// @ requires acc(s.cb) && acc(t.cb)
// @ ensures  acc(s.cb) && acc(t.cb)
func sameSlot(s, t *incBox) {
	s.cb = t.cb
}
