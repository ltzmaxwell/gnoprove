// @ invariant acc(g.X) && g.X == 1
package sib1

type T struct{ X int }

var g = &T{X: 1}

// @ ensures g.X == 1
func F() {
	poke()
}
