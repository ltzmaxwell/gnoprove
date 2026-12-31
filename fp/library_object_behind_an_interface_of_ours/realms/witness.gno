// PKGPATH: gno.land/r/demo/libraryobjectbehindaninterfaceofours
package libraryobjectbehindaninterfaceofours

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type own interface{ Run() }

// @ ensures result == 5
func F(cur realm) int {
	var i own = num.NewW(oth.B)
	i.Run()
	return 5
}
