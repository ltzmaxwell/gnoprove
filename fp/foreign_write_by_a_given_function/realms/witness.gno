// PKGPATH: gno.land/r/demo/foreignwritebyagivenfunction
package foreignwritebyagivenfunction

import "gno.land/r/demo/oth"

var g oth.B

var n int

// @ ensures n == 5
func F() {
	f := oth.Handler()
	if f == nil {
		panic("none")
	}
	f(&g)
	n = 5
}
