// PKGPATH: gno.land/r/demo/incrementofaforeignvariable
package incrementofaforeignvariable

import "gno.land/r/demo/oth"

// @ ensures result == 5
func F(cur realm) int {
	oth.X++
	return 5
}
