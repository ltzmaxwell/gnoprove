// PKGPATH: gno.land/r/demo/foreignobjectfromalistliteral
package foreignobjectfromalistliteral

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type hold struct{ b *num.Box }

// @ ensures result == 5
func F(cur realm) int {
	x := []*hold{{b: oth.B}}[0]
	p := &num.P{x.b}
	p.Set()
	return 5
}
