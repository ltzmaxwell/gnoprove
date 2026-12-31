// PKGPATH: gno.land/r/demo/librarywritesapromotedobject
package librarywritesapromotedobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type In struct{ B *num.Box }

type Out struct{ In }

// @ ensures result == 5
func F(cur realm) int {
	x := Out{In{oth.B}}
	num.Set(x.B)
	return 5
}
