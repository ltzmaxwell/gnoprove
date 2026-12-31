// PKGPATH: gno.land/r/demo/librarywritesthroughapointertoapointer
package librarywritesthroughapointertoapointer

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	x := oth.B
	num.Set(&x)
	return 5
}
