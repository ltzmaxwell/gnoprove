// PKGPATH: gno.land/r/demo/libraryclearsaforeignmap
package libraryclearsaforeignmap

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	q := oth.M
	num.Clear(&q)
	return 5
}
