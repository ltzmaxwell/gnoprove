// PKGPATH: gno.land/r/demo/foreignobjectwriteswhatafunctionreturns
package foreignobjectwriteswhatafunctionreturns

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var b = &num.Box{}

// @ ensures result == 5
func F(cur realm) int {
	oth.Q.Put(func() *num.Box { return b })
	return 5
}
