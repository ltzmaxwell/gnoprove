// PKGPATH: gno.land/r/demo/fixedcall
package fixedcall

import "gno.land/p/demo/fixedbox"

// The library writes its own fixed box, reached through a helper's result.
func Set(cur realm) { fixedbox.Set() }
