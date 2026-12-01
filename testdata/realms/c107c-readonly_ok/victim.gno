// PKGPATH: gno.land/r/gnoprove/realms/c107clvictim

package c107clvictim

var held = []string{"x", "y"}

// Names hands out the list this realm allocated: a caller receives a
// slice stamped by this realm.
func Names() []string {
	return held
}
