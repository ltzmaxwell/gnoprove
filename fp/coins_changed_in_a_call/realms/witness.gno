// PKGPATH: gno.land/r/demo/wit
package wit

import (
	"chain"

	"gno.land/p/demo/hold"
)

// @ use "chain/origsend"

// @ requires ownsAll(c) && len(c) <= cap(c)
// @ ensures result
func Same(c chain.Coins) bool {
	a := c.AmountOf("ugnot")
	hold.Clear(c)
	return c.AmountOf("ugnot") == a
}
