// PKGPATH: gno.land/r/demo/librarywritesapromotedmap
package librarywritesapromotedmap

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type In struct{ M map[int]int }

type Out struct{ In }

// @ ensures result == 5
func F(cur realm) int {
	x := Out{In{oth.M}}
	num.Set(x.M)
	return 5
}
