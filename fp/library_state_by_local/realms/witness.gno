// PKGPATH: gno.land/r/demo/fixedcall
package fixedcall

import "gno.land/p/demo/fixedbox"

// The realm keeps the library's fixed box in a local, then hands it back.
func Set(cur realm) {
	b := fixedbox.Get()
	fixedbox.Set(b)
}
