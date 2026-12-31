// PKGPATH: gno.land/r/demo/libraryswitchesonanamedpointer
package libraryswitchesonanamedpointer

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Sw(oth.B)
	return 5
}
