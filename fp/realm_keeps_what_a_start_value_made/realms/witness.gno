// PKGPATH: gno.land/r/demo/rkwsv
package rkwsv

import "gno.land/p/demo/lc"

var g *lc.T

// @ ensures result == 5
func F() int {
	g = lc.New()
	return 5
}
