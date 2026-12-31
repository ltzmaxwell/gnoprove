// PKGPATH: gno.land/r/demo/exportedvariableandavaluehandedon
package exportedvariableandavaluehandedon

import "gno.land/p/demo/num"

type H interface{ Run() }

var X int

var B = &num.Box{}

// @ requires h != nil
// @ ensures result == 0
func F(h H) int {
	a := X
	h.Run()
	return X - a
}
