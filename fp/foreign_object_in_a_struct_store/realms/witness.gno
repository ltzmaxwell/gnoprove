// PKGPATH: gno.land/r/demo/foreignobjectinastructstore
package foreignobjectinastructstore

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

func fill(p *num.H) { *p = num.H{B: oth.B} }

// @ ensures result == 5
func F(cur realm) int {
	x := &num.H{}
	fill(x)
	num.Set(x.B)
	return 5
}
