// PKGPATH: gno.land/r/demo/foreignobjectthroughamethodtakenasavalue
package foreignobjectthroughamethodtakenasavalue

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var keep map[int]*num.K

type T struct{ x int }

func (t *T) Take(m map[int]*num.K) { keep = m }

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	num.Fire(&T{}, g)
	oth.FM(cross(cur), keep)
	num.Set(g.Get())
	return 5
}
