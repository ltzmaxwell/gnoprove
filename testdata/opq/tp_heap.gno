package tp_heap

import "x/lib"

type W struct{ V []*lib.T }

// @ ensures res0 == 1
func Run() int {
	q := []*lib.T{{X: 1}}
	w := &W{V: []*lib.T{{X: 1}}}
	lib.Run(func() { w.V = q; w.V[0].X = 7 })
	return q[0].X
}
