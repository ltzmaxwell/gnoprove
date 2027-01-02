// PKGPATH: gno.land/r/demo/anotherrealmsmethodgetsacallerslist
package anotherrealmsmethodgetsacallerslist

import (
	"gno.land/p/demo/lg"
	"gno.land/r/demo/oth"
)

var n int

// @ ensures n == 5
func F() {
	lg.Give(oth.Get())
	n = 5
}
