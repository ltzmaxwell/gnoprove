// PKGPATH: gno.land/r/demo/wit
package wit

import (
	"gno.land/p/demo/hold"
	"gno.land/r/demo/boxes"
)

var f = hold.Clear

func Set(cur realm) {
	f(boxes.Get())
}
