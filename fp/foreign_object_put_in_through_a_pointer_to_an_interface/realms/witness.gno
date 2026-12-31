// PKGPATH: gno.land/r/demo/foreignobjectputinthroughapointertoaninterface
package foreignobjectputinthroughapointertoaninterface

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type ow struct{}

func (ow) Do(k num.Putter) { zz := &k; (*zz).Put(oth.B) }

// @ ensures result == 5
func F(cur realm) int {
	num.GoP(ow{})
	return 5
}
