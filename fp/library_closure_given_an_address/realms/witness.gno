// PKGPATH: gno.land/r/demo/libraryclosuregivenanaddress
package libraryclosuregivenanaddress

import "gno.land/p/demo/num"

type H interface{ Run() }

var X int

var Put = num.MkPut()

// @ requires h != nil
// @ ensures result == 0
func F(h H) int {
	a := X
	h.Run()
	return X - a
}
