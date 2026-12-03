// PKGPATH: gno.land/r/demo/k103a
package k103a

var total int

// @ ensures total >= 0
func Deposit(cur realm, n int) {
	if cur.Previous().PkgPath() != "gno.land/r/demo/k103b" {
		total = -1
		return
	}
	total += n
}
