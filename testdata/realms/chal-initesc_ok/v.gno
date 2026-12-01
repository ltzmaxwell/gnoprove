// PKGPATH: gno.land/r/gnoprove/realms/chalinitv

// chal-initesc's control: y is not captured, so C2's run cannot touch it and
// seenY == 1 survives the re-entry; only the captured x is forgotten.
package chalinitv

import (
	"gno.land/r/gnoprove/realms/chalinitc1"
	"gno.land/r/gnoprove/realms/chalinitc2"
)

var seen int

var seenY int

// @ ensures seenY == 1
func init() {
	x := 0
	y := 0
	chalinitc1.SetClosure(func() {
		x = 0
	})
	x = 1
	y = 1
	chalinitc2.Run()
	seen = x
	seenY = y
}

// @ ensures res0 == seenY
func SeenY() int {
	return seenY
}
