// PKGPATH: gno.land/r/demo/main

package main

import (
	"gno.land/r/demo/alice"
	"gno.land/p/demo/peter"
)

// Exec passes an object main allocated: the returned closure writes main's
// own object, so no stamp check is owed at the creating call.
func Exec(cur realm) *peter.Obj {
	own := &peter.Obj{N: 1}
	alice.SetClosure(cross(cur), peter.F(own))
	alice.ExecuteClosure(cross(cur))
	return own
}
