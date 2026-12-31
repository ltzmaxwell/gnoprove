// PKGPATH: gno.land/r/demo/foreignobjectputinakeeperweget
package foreignobjectputinakeeperweget

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type ow2 struct{}

func (ow2) Fill(k *num.K) { k.Put(oth.B) }

// @ ensures result == 5
func Lent(cur realm) int {
	h := &num.H2{F: ow2{}}
	h.Go()
	return 5
}
