// PKGPATH: gno.land/r/demo/foreignrealmcallsourfunctionwithitsobject
package foreignrealmcallsourfunctionwithitsobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	oth.Each(func(b *num.Box) { num.SetB(b) })
	return 5
}
