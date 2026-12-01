package d01

import "x/lib"

// function-typed field returning a pointer to another node
// @ ensures res0 == 0
func D01() int {
	m := &lib.N{}
	n := &lib.N{G: func() *lib.N { return m }}
	lib.PokeN(n)
	return m.X
}
