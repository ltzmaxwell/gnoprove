// PKGPATH: gno.land/r/rri
package rri

var total int

// @ invariant total >= 0
 // @ && total <= 10
func Add(cur realm, n int) {
	if n > 0 {
		total = n
	}
}

func Total() int { return total }
