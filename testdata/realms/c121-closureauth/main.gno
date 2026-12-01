// PKGPATH: gno.land/r/demo/main

package main

import (
	"gno.land/r/demo/alice"
	"gno.land/p/demo/peter"
)

// ExecPreviouslyGood and ExecBad call peter.F with alice's object: the
// returned closure writes the object under main's authority (borrow rule
// #3), so the creating call asserts the object is main's. The VM panics in
// both functions.
func ExecPreviouslyGood(cur realm) *peter.Obj {
	alice.SetClosure(cross(cur), peter.F(alice.Obj()))
	alice.ExecuteClosure(cross(cur))
	return alice.Obj()
}

func ExecBad(cur realm) *peter.Obj {
	alice.SetClosure(cross(cur), peter.F(alice.Obj()))
	alice.ExecuteClosure(cross(cur))
	return alice.Obj()
}
