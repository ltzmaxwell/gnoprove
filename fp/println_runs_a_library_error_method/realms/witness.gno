// PKGPATH: gno.land/r/demo/printlnrunsalibraryerrormethod
package printlnrunsalibraryerrormethod

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	println(&num.E{B: oth.B})
	return 5
}
