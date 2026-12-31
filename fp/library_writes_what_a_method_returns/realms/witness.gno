// PKGPATH: gno.land/r/demo/librarywriteswhatamethodreturns
package librarywriteswhatamethodreturns

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type X struct{}

func (X) Get() *num.Box { return oth.B }

// @ ensures result == 5
func F(cur realm) int {
	num.Set(X{})
	return 5
}
