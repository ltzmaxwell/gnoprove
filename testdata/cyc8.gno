package cyc8

import "x/cyc"

// A value receiver holding the cyclic pointer, behind a contract-less foreign method.
// @ ensures result == 1
func W() int {
	n4 := &cyc.L{V: 1}
	n3 := &cyc.L{L: n4}
	n2 := &cyc.L{L: n3}
	n1 := &cyc.L{L: n2}
	h := cyc.H{P: &cyc.L{L: n1}}
	h.Set()
	return n4.V
}
