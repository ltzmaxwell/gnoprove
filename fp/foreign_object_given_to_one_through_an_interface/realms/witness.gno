// PKGPATH: gno.land/r/demo/foreignobjectgiventoonethroughaninterface
package foreignobjectgiventoonethroughaninterface

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type ow struct{}

func (ow) Do(y func(*num.Box)) { y(oth.B) }

// @ ensures result == 5
func Lit(cur realm) int {
	num.Go(ow{})
	return 5
}

// @ ensures result == 5
func Meth(cur realm) int {
	h := num.NewH(ow{})
	h.Go()
	return 5
}
