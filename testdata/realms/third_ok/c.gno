// PKGPATH: gno.land/r/tests/vm/crossrealm

// C: verbatim from gno.land/r/tests/vm/crossrealm (crossrealm.gno:128-135),
// the package v.gno imports. Not proved; it runs whatever closure was set.
package crossrealm

var Closure2 func(realm)

func SetClosure2(cur realm, f func(realm)) {
	Closure2 = f
}
func ExecuteClosureCross(cur realm) {
	Closure2(cross(cur))
}
