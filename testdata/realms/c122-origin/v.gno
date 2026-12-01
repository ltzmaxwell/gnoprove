// PKGPATH: gno.land/r/gnoprove/realms/c122origin
package c122origin

// Check is an AssertOriginCall-style gate: the caller must be the user realm.
// @ requires cur.Previous().IsUser()
func Check(cur realm) {
	if !cur.Previous().IsUser() {
		panic("not a user frame")
	}
	// @ assert cur.Previous().IsUser()
}
