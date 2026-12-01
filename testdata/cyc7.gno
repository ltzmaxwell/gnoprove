package cyc7

import "x/cyc"

// Mutually self-referring types, behind a contract-less foreign call.
// @ ensures result == 1
func W() int {
	b3 := &cyc.B{V: 1}
	a3 := &cyc.A{B: b3}
	b2 := &cyc.B{A: a3}
	a2 := &cyc.A{B: b2}
	b1 := &cyc.B{A: a2}
	a := &cyc.A{B: b1}
	cyc.SetAB(a)
	return b3.V
}
