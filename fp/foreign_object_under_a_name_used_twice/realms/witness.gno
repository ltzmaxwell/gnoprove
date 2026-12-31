// PKGPATH: gno.land/r/demo/foreignobjectunderanameusedtwice
package foreignobjectunderanameusedtwice

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func NameClash(cur realm) int {
	b := oth.B
	_ = func(b int) int { return b }
	num.SetAll([]*num.Box{&num.Box{}, b})
	return 5
}
