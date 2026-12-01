// PKGPATH: gno.land/r/gnoprove/realms/c107dcutv
// The launder_g shape: a /p/ type-pun converter takes another realm's
// readonly pointer; the model reports the cut where the call hands it over.
package c107dcutv

import (
	"gno.land/p/c107d/launderpkg"
	o "gno.land/r/gnoprove/realms/c107dcuto"
)

func Main(cur realm) {
	imm := o.GetImm()
	tamper := launderpkg.Convert(imm)
	tamper.Set("pwnd")
}
