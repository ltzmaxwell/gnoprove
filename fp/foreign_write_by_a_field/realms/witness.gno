// PKGPATH: gno.land/r/demo/foreignwritebyafield
package foreignwritebyafield

import "gno.land/r/demo/oth"

var g oth.B

var n int

// @ ensures n == 5
func F() {
	h := oth.Get()
	if h == nil {
		panic("none")
	}
	f := h.Do
	if f == nil {
		panic("none")
	}
	f(&g)
	n = 5
}
