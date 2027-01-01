// PKGPATH: gno.land/r/demo/onecallgivesanotherrealmsobject
package onecallgivesanotherrealmsobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

func two() (*num.Box, int) { return oth.B, 5 }

// @ ensures result == 5
func F(cur realm) int {
	w := num.Get()
	w.Write(two())
	return 5
}
