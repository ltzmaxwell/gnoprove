// PKGPATH: gno.land/r/demo/foreignobjectinalibraryliteral
package foreignobjectinalibraryliteral

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type mine struct{}

func (mine) Get() *num.Box { return oth.B }

// @ ensures result == 5
func LibLiteral(cur realm) int {
	g := num.NewT(oth.B)
	g.SetF()
	return 5
}
