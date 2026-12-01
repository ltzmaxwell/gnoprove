package fpr1

import "x/lib"

var g = &lib.T{X: 1}

// A reaches an opaque call, so a call to A is opaque in the final pass only.
func A() {
	lib.Fire()
}

// C's cyclic local meets the opaque call to A: the final pass refuses it.
func C() {
	q := &lib.C1{}
	A()
	_ = q
}

// @ requires acc(g.X) && g.X == 1
// @ ensures acc(g.X) && g.X == 1
func B() {
	C()
}
