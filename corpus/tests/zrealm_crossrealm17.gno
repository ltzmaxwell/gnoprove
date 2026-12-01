// PKGPATH: gno.land/r/crossrealm
package crossrealm

import (
	"chain/runtime/unsafe"

	crossrealm "gno.land/r/tests/vm/crossrealm"
)

type container struct{ *fooer }

// @ requires cur.PkgPath() == "gno.land/r/crossrealm"
func (container) Foo(cur realm) {
	println("hello container " + unsafe.CurrentRealm().PkgPath())
}

// @ ensures unchanged(f)
func (container) Bar() {
	println("hello container " + unsafe.CurrentRealm().PkgPath())
}

type fooer struct{}

var f *fooer

// @ requires cur.PkgPath() == "gno.land/r/crossrealm"
// @ ensures f != nil
func main(cur realm) {
	f = &fooer{}
	c := &container{f}
	crossrealm.SetFooer(cross(cur), c)
	// crossrealm.CallFooerFooCur(cur) <- panics: cannot cur-call to
	// external realm function
	// gno.land/r/tests/vm/crossrealm.crossrealm<VPBlock(2,1)>.CallFooerFooCur
	// from gno.land/r/crossrealm_test
	// crossrealm.CallFooerFooCur(cross) <-- panics: cannot cross-call to
	// external realm function gno.land/r/crossrealm_test.Foo from
	// gno.land/r/tests/vm/crossrealm
	crossrealm.CallFooerFooCross(cross(cur))
	crossrealm.CallFooerBar()
	crossrealm.CallFooerBarCrossing(cross(cur))
	print(".")
}

// Output:
// hello container gno.land/r/crossrealm
// hello container gno.land/r/crossrealm
// hello container gno.land/r/tests/vm/crossrealm
// .
