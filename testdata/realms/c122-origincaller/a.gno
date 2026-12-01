// PKGPATH: gno.land/r/gnoprove/realms/c122origincallera
package c122origincallera

import "gno.land/r/gnoprove/realms/c122origincaller"

// Call crosses into the origin-caller check realm.
func Call(cur realm) {
	c122origincaller.Check(cross(cur))
}
