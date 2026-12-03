package tp_loop

import "x/lib"

// @ ensures res0 == 1
func Run() int {
	q := []*lib.T{{X: 1}}
	k := q
	// @ invariant k[0].X == 1
	for i := 0; i < 2; i = i + 1 {
		k = []*lib.T{{X: 1}}
		lib.Run(func() { k[0].X = 7 })
	}
	return k[0].X
}

// @ ensures res0 == 1
func One() int { return 1 }
