// PKGPATH: gno.land/r/gnoprove/realms/c107arefvarv
// The ref0 shape: &x of the realm's own package variable is stamped with the
// realm's context, so a store through the pointer passes the write check.
package c107arefvarv

var x int

type box struct{ n int }

var bx box

// @ ensures x == 2
func Set(cur realm) {
	p := &x
	*p = 2
}

// @ ensures bx.n == 3
func SetField(cur realm) {
	p := &bx.n
	*p = 3
}
