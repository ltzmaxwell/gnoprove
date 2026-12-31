// PKGPATH: gno.land/r/demo/libraryobjectgivenanelement
package libraryobjectgivenanelement

import "gno.land/p/demo/num"

type H interface{ Run() }

type t struct{ N int }

var O = [1]t{}

var B = &num.Box{}

// @ requires h != nil
// @ ensures result == 0
func F(h H) int {
	a := O[0].N
	h.Run()
	return O[0].N - a
}
