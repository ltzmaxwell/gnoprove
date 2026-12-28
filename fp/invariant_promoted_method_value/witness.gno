package invpromo

// @ invariant n == 1

var n = 1

type t struct{}

// set breaks the invariant; it is reached only through f, and owes nothing.
func (t) set() { n = 9 }

type outer struct{ t }

var f = outer{}.set

// @ ensures result == 1
func Do() int {
	f()
	return n
}
