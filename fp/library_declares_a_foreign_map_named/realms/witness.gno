// PKGPATH: gno.land/r/demo/librarydeclaresaforeignmapnamed
package librarydeclaresaforeignmapnamed

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Take(oth.M)
	return 5
}
