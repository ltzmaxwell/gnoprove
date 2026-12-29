// PKGPATH: gno.land/r/demo/functiontypethatwrites
package functiontypethatwrites

import "gno.land/r/demo/oth"

var X int

// @ ensures true
func F(cur realm) {
	oth.B.Put(&X)
}
