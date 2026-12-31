// PKGPATH: gno.land/r/demo/foreignobjectinalistofthereceiver
package foreignobjectinalistofthereceiver

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var X *num.L

// @ ensures result == 5
func F(cur realm) int {
	x := &num.Box{}
	l := &num.L{B: x, Next: &num.L{B: oth.B}}
	X = l
	l.Set()
	return 5
}
