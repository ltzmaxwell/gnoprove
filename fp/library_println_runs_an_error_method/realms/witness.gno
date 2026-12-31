// PKGPATH: gno.land/r/demo/libraryprintlnrunsanerrormethod
package libraryprintlnrunsanerrormethod

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Show(&num.E{B: oth.B})
	return 5
}
