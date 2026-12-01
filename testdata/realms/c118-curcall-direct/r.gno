// PKGPATH: gno.land/r/gnoprove/realms/c118directr
// The callee: a crossing function of another realm.
package c118directr

var total int64

func Mint(cur realm, n int64) {
	total += n
}
