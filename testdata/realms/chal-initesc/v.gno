// PKGPATH: gno.land/r/gnoprove/realms/chalinitv

// V's init hands C1 a closure over a local, then calls C2, which runs it.
package chalinitv

import (
	"gno.land/r/gnoprove/realms/chalinitc1"
	"gno.land/r/gnoprove/realms/chalinitc2"
)

var seen int

// @ ensures seen == 1
func init() {
	x := 0
	chalinitc1.SetClosure(func() {
		x = 0
	})
	x = 1
	chalinitc2.Run()
	seen = x
}

// @ ensures res0 == seen
func Seen() int {
	return seen
}
