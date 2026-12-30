// PKGPATH: gno.land/r/demo/librarywritesaforeignobjectinanarray
package librarywritesaforeignobjectinanarray

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Set([1]*num.S{&num.S{oth.B}})
	return 5
}
