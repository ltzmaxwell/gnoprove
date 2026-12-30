// PKGPATH: gno.land/r/demo/foreignobjectfromaninterfacefield
package foreignobjectfromaninterfacefield

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type mine struct{}

func (mine) Get() *num.Box { return oth.B }

// @ ensures result == 5
func IfaceField(cur realm) int {
	v := num.VI{mine{}}
	v.SetAll()
	return 5
}
