// PKGPATH: gno.land/r/demo/foreignobjectrunthroughaninterface
package foreignobjectrunthroughaninterface

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	g := &num.Box{}
	var w num.Writer = &num.HK{K: oth.K}
	w.Write(g)
	return 5
}
