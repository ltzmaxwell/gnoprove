// PKGPATH: gno.land/r/demo/hiddenmethodgotbyembeddingalibrarytype
package hiddenmethodgotbyembeddingalibrarytype

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var b0 = &num.Box{}

// @ ensures result == 5
func F(cur realm) int {
	oth.Get().Do(b0)
	return 5
}
