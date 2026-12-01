// PKGPATH: gno.land/r/gnoprove/realms/t199realmctx
// T199: the realm-context builtins are callable from a clause through the
// pure spec-model functions in std/realm, and read the same frame
// expressions the body's own reads do.
package t199realmctx

import "chain/runtime/unsafe"

// @ use "std/realm"

// A contract can now name the current realm's classification and the
// previous realm, which a specification could not do with unsafe.
// @ requires currentRealm().IsCode() == (currentRealm().PkgPath() != "")
// @ ensures previousRealm().PkgPath() == old(previousRealm().PkgPath())
func Read() bool {
	r := unsafe.CurrentRealm()
	p := unsafe.PreviousRealm()
	_ = p
	return r.IsCode()
}

// In a crossing frame the id is a body local, and the three model functions
// are exactly the three body reads.
func Check(cur realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	p := unsafe.PreviousRealm()
	a := unsafe.OriginCaller()
	// @ assert currentRealm() == r
	// @ assert previousRealm() == p
	// @ assert originCaller() == a
	_ = cur
	_ = r
	_ = p
	_ = a
}
