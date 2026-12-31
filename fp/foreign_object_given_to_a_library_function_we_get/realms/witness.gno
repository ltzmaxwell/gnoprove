// PKGPATH: gno.land/r/demo/foreignobjectgiventoalibraryfunctionweget
package foreignobjectgiventoalibraryfunctionweget

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	h := &num.H{F: func(y func(*num.Box)) { y(oth.B) }}
	h.Go()
	return 5
}
