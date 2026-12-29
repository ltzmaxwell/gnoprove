package faultslotaddr

// A pointer to a slot is a store that owes no fit: `*p = g` would put any
// function where C_call is trusted. So the address of a slot is refused by
// name, and so is a slot whose type has a pointer method, which takes it.

/*@
contract Inc(a int) int
  requires a >= 0
  ensures  result > a
@*/

type box struct {
	n int
	// @ slot Inc
	cb func(int) int
}

// @ slot Inc
var hook func(int) int

// @ requires acc(b.cb)
// @ ensures  res0 > 5
func viaField(b *box) int {
	p := &b.cb
	*p = func(a int) int { return 0 }
	return b.cb(5)
}

func viaGlobal() {
	p := &hook
	*p = nil
}

type F func(int) int

func (f *F) Clear() { *f = nil }

type fbox struct {
	// @ slot Inc
	cb F
}
