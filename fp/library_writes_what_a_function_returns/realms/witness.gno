// PKGPATH: gno.land/r/demo/librarywriteswhatafunctionreturns
package librarywriteswhatafunctionreturns

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Set(func() *num.Box { return oth.B })
	return 5
}
