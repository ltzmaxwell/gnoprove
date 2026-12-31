// PKGPATH: gno.land/r/demo/methodofapromotedforeignobject
package methodofapromotedforeignobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var b = &num.Box{}

type In struct{ Q *num.Q }

type Out struct{ In }

// @ ensures result == 5
func F(cur realm) int {
	x := Out{In{oth.Q}}
	x.Q.Put(b)
	return 5
}
