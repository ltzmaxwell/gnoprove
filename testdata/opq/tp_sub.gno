package tp_sub

import "x/lib"

// @ ensures res0 == 1
func Run() int {
	q := []*lib.T{{X: 1}, {X: 1}}
	k := q[1:]
	lib.Run(func() { k[0].X = 7 })
	return q[1].X
}
