// PKGPATH: gno.land/r/demo/libraryreturnsaforeignmapnamed
package libraryreturnsaforeignmapnamed

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Take(oth.M)
	return 5
}
