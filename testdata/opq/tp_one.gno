package tp_one

import "x/lib"

// @ ensures res0 == 5
func Run() int {
	q := []*lib.T{{X: 1}}
	k := q
	n := 5
	lib.Run(func() { _ = q; _ = k })
	return n
}
