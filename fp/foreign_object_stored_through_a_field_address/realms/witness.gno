// PKGPATH: gno.land/r/demo/foreignobjectstoredthroughafieldaddress
package foreignobjectstoredthroughafieldaddress

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type my struct {
	b *num.Box
	n int
}

// @ ensures result == 5
func F(cur realm) int {
	h := &my{}
	num.Load(&h.b, oth.B)
	x := h.b
	num.SetB(x)
	return 5
}
