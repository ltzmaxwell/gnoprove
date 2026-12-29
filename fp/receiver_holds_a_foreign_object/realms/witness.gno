// PKGPATH: gno.land/r/demo/receiverholdsaforeignobject
package receiverholdsaforeignobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var X int

// @ ensures true
func F(cur realm) {
	h := &num.H{oth.S}
	h.Do(&X)
}
