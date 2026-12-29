// PKGPATH: gno.land/r/demo/embeddedfieldsetbyaninterface
package embeddedfieldsetbyaninterface

import "gno.land/p/demo/num"

type hid = num.N

type cell struct{ hid }

type I interface{ Set(n int) }

/*@
predicate Good(t *cell) {
	acc(t.hid) && t.hid == 0
}
@*/

// @ ensures result == 0
func F() int {
	t := &cell{}
	// @ fold Good(t)
	var i I = t
	i.Set(5)
	// @ unfold Good(t)
	return int(t.hid)
}
