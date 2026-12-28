// PKGPATH: gno.land/r/demo/wit
package wit

import (
	"gno.land/p/demo/hold"
	"gno.land/r/demo/boxes"
)

func Set(cur realm) {
	hold.Clear(boxes.Get())
}
