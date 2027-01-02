// PKGPATH: gno.land/r/rtl
package rtl

// @ invariant total >= 0
// @ && total <= 1000
// && total <= 10
var total int

func Add(cur realm, n int) {
	if n > 0 && n <= 1000 {
		total = n
	}
}

func Total() int { return total }
