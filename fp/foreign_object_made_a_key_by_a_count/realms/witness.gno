// PKGPATH: gno.land/r/demo/foreignobjectmadeakeybyacount
package foreignobjectmadeakeybyacount

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func KeyIncDec(cur realm) int {
	m := map[*num.Box]int{&num.Box{}: 1}
	m[oth.B]++
	num.SetKs(m)
	return 5
}
