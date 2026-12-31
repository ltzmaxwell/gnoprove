// PKGPATH: gno.land/r/demo/foreignrealmgetsourmethodfromaresult
package foreignrealmgetsourmethodfromaresult

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type V struct{}

func (V) Visit(b *num.Box) {
	k := num.NewK(b)
	k.Set()
}

// @ ensures result == 5
func F(cur realm) int {
	oth.Ask(func() oth.Visitor { return V{} })
	return 5
}
