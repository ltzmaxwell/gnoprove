// PKGPATH: gno.land/r/demo/anotherrealmsobjectwritesacallerslist
package anotherrealmsobjectwritesacallerslist

import (
	"gno.land/p/demo/lw"
	"gno.land/r/demo/oth"
)

var n int

// @ ensures n == 5
func F() {
	oth.Get().Use(&lw.T{})
	n = 5
}
