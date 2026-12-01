// PKGPATH: gno.land/r/gnoprove/realms/c118direct
// The caller. Called with its own cur, without cross: the VM refuses.
package c118direct

import r "gno.land/r/gnoprove/realms/c118directr"

func Mint(cur realm) {
	r.Mint(cur, 1)
}
