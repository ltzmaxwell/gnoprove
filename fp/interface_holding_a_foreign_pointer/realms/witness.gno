// PKGPATH: gno.land/r/demo/interfaceholdingaforeignpointer
package interfaceholdingaforeignpointer

import "gno.land/r/demo/oth"

// @ ensures result == 5
func F(cur realm) int {
	var i any = oth.P
	pp := &i
	*pp = nil
	return 5
}
