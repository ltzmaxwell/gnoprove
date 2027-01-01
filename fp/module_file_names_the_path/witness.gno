// PKGPATH: gno.land/r/demo/mfntp
package mfntp

var n int

// @ ensures result == 5
func F() int {
	n = 5
	return n
}
