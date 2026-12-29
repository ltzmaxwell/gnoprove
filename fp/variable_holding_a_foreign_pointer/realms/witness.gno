// PKGPATH: gno.land/r/demo/variableholdingaforeignpointer
package variableholdingaforeignpointer

import "gno.land/r/demo/oth"

// @ ensures result == 5
func F(cur realm) int {
	q := oth.P
	pp := &q
	*pp = nil
	return 5
}
