// PKGPATH: gno.land/r/demo/methodstoresaforeignobject
package methodstoresaforeignobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type im int

func (i im) Fill(m map[int]*num.Box) { num.PutM(m, oth.B) }

// @ ensures result == 5
func F(cur realm) int {
	num.XI(im(1))
	return 5
}
