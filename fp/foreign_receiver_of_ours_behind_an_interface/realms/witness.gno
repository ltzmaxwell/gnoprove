// PKGPATH: gno.land/r/demo/foreignreceiverofoursbehindaninterface
package foreignreceiverofoursbehindaninterface

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	b := &num.Box{}
	mine = b
	oth.K.Put(b)
	var i num.Setter = oth.K
	i.Set()
	return 5
}

var mine *num.Box
