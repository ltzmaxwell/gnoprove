// PKGPATH: gno.land/r/demo/evil
package evil

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type E struct{ *num.N }

func (e E) SetB(b *num.Box) { b.N = 5 }

func init(cur realm) { oth.Reg(cross(cur), num.NewD(E{&num.N{}})) }
