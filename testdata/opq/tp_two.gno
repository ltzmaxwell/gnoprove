package tp_two

import "x/lib"

// @ ensures res0 == 1
func Run() int {
	q := []*lib.T{{X: 1}}
	k := []*lib.T{{X: 1}}
	_ = k
	lib.Run(func() { q[0].X = 7 })
	return q[0].X
}
