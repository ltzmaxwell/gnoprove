// PKGPATH: gno.land/r/demo/promotedmethodofaforeignobject
package promotedmethodofaforeignobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var g = &num.Box{}

type I interface{ Put(x *num.Box) }

type D struct{ *num.Box }

func do(i I) { i.Put(g) }

// @ ensures result == 5
func F(cur realm) int {
	do(D{oth.B})
	return 5
}
