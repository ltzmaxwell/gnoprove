// PKGPATH: gno.land/r/demo/libraryrunsaforeignmethod
package libraryrunsaforeignmethod

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var X int

// @ ensures true
func F(cur realm) {
	num.Do(oth.S, &X)
}
