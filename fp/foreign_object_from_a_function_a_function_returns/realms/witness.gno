// PKGPATH: gno.land/r/demo/foreignobjectfromafunctionafunctionreturns
package foreignobjectfromafunctionafunctionreturns

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

func get() *num.Box { return oth.B }

func mk() func() *num.Box { return get }

// @ ensures result == 5
func Twice(cur realm) int {
	num.Maker(mk).Set()
	return 5
}
