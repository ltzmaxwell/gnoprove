// PKGPATH: gno.land/r/demo/foreignrealmgetsourfunctionfromamethod
package foreignrealmgetsourfunctionfromamethod

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

func put(b *num.Box) {
	k := num.NewK(b)
	k.Set()
}

type G struct{}

func (G) Give() func(b *num.Box) { return put }

// @ ensures result == 5
func F(cur realm) int {
	oth.AskF(G{})
	return 5
}
