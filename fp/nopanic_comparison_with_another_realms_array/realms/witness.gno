// PKGPATH: gno.land/r/demo/nopaniccomparisonwithanotherrealmsarray
package nopaniccomparisonwithanotherrealmsarray

import "gno.land/r/demo/oth"

var a [2]int

// @ nopanic
func F(cur realm) bool {
	return a == oth.AA
}
