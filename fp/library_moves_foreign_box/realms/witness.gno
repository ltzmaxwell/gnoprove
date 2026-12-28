// PKGPATH: gno.land/r/demo/contents
package contents

import (
	"gno.land/p/demo/hold"
	"gno.land/r/demo/boxes"
)

func Set(cur realm) {
	a := &hold.Hold{}
	b := &hold.Hold{B: boxes.Get()}
	hold.Copy(a, b)
	a.Run()
}
