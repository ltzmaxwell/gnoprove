// PKGPATH: gno.land/r/crossrealm
package crossrealm

import (
	"chain/runtime/unsafe"

	crossrealm "gno.land/r/tests/vm/crossrealm"
)

type fooer struct{}

// @ requires cur.PkgPath() == "gno.land/r/crossrealm"
func (fooer) Foo(cur realm) {
	println("hello " + unsafe.CurrentRealm().PkgPath())
}

// @ ensures unchanged(f)
func (fooer) Bar() {
	println("hello " + unsafe.CurrentRealm().PkgPath())
}

var f *fooer

// @ ensures f != nil
func init(cur realm) {
	println("init")
	f = &fooer{}
	crossrealm.SetFooer(cross(cur), f)
	// crossrealm.CallFooerFooCur(cross) <-- panics: cannot cur-call to
	// external realm function gno.land/r/crossrealm_test.Foo from
	// gno.land/r/tests/vm/crossrealm
	crossrealm.CallFooerFooCross(cross(cur))
	crossrealm.CallFooerBar()
	crossrealm.CallFooerBarCrossing(cross(cur))
}

// @ requires cur.PkgPath() == "gno.land/r/crossrealm"
func main(cur realm) {
	print(".")
}

// Output:
// init
// hello gno.land/r/crossrealm
// hello gno.land/r/crossrealm
// hello gno.land/r/tests/vm/crossrealm
// .
