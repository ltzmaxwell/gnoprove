package invunexp

// @ invariant n == 1

var n = 1

type B interface{ set() }

type t struct{}

// set breaks the invariant; it is reached only through B, and owes nothing.
func (t) set() { n = 9 }

// @ ensures result == 1
func Do() int {
	var b B = t{}
	b.set()
	return n
}
