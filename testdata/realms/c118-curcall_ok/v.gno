// PKGPATH: gno.land/r/gnoprove/realms/c118ok
// Row 3 same-realm: our own crossing function takes cur; another realm's
// takes cross(cur), which is the only way across.
package c118ok

import r "gno.land/r/gnoprove/realms/c118okr"

var total int64

func Add(cur realm, n int64) {
	total += n
}

func Call(cur realm) {
	Add(cur, 1)
	r.Add(cross(cur), 1)
}
