// PKGPATH: gno.land/r/demo/likeunsafe
package likeunsafe

import "gno.land/p/demo/runtime/unsafe"

// @ ensures result == 0
func F() int {
	x := new(int)
	unsafe.OriginCaller(x)
	return *x
}
