// PKGPATH: gno.land/p/demo/lwiov
package lwiov

var n int

// @ ensures result == 5
func F() int {
	n = 5
	return n
}
