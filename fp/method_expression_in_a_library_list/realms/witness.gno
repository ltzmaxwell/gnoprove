// PKGPATH: gno.land/r/demo/methodexpressioninalibrarylist
package methodexpressioninalibrarylist

import (
	"gno.land/p/demo/num"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Do()
	return 5
}
