// PKGPATH: gno.land/r/demo/foreignrealmcallsourmethodwithitsobject
package foreignrealmcallsourmethodwithitsobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type V struct{}

func (V) Visit(b *num.Box) { num.SetB(b) }

// @ ensures result == 5
func F(cur realm) int {
	oth.Each(V{})
	return 5
}
