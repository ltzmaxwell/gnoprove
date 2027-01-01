// PKGPATH: gno.land/p/demo/lwiof
package lwiof

type S struct{ n int }

var s S

// @ ensures result == 5
func F() int {
	s.n = 5
	return s.n
}
