// PKGPATH: gno.land/r/demo/lcat
package lcat

import "gno.land/p/demo/retag"

// @ ensures result
func F() bool {
	x := 0
	retag.Three(&x)
	_, ok := any(x).(int)
	return ok
}
