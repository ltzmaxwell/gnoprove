// PKGPATH: gno.land/r/demo/foreignobjectfromafunctionreceiver
package foreignobjectfromafunctionreceiver

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

func get() *num.Box { return oth.B }

// @ ensures result == 5
func RecvFunc(cur realm) int {
	num.Fn(get).SetAll()
	return 5
}
