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

var f crossrealm.Fooer

// @ ensures f != nil
func init(cur realm) {
	println("init")
	f = crossrealm.SetFooer(cross(cur), &fooer{})
	crossrealm.CallFooerFooCur(cross(cur))
}

// @ requires cur.PkgPath() == "gno.land/r/crossrealm"
// @ requires f != nil
func main(cur realm) {
}

// Error:
// cannot cur-call to external realm function gno.land/r/crossrealm.Foo from gno.land/r/tests/vm/crossrealm
