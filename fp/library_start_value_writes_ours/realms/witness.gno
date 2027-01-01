// PKGPATH: gno.land/r/demo/lsvwo
package lsvwo

import "gno.land/p/demo/lc"

// @ ensures result == 5
func F() int {
	x := &lc.T{}
	lc.Set(x)
	return 5
}
