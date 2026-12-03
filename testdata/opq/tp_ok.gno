package tp_ok

import "x/lib"

// @ ensures res0 == 5
func Run() int {
	q := []*lib.T{{X: 1}}
	k := []*lib.T{{X: 1}}
	n := 5
	lib.Run(func() { _ = q; _ = k })
	return n
}
