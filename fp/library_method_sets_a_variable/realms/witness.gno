// PKGPATH: gno.land/r/demo/setbylib
package setbylib

import (
	"gno.land/p/demo/hook"
	"gno.land/p/demo/num"
)

var X num.Num

// @ requires h != nil
// @ ensures result == 0
func F(h hook.H) int {
	a := int(X)
	h.Run()
	return int(X) - a
}
