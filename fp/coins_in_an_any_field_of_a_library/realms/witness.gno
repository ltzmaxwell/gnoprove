// PKGPATH: gno.land/r/demo/coinsinananyfieldofalibrary
package coinsinananyfieldofalibrary

import (
	"chain"
	"gno.land/p/demo/num"
)

// @ use "chain/origsend"

// @ ensures result == result2
func B(cur realm) (int64, int64) {
	c := chain.Coins{chain.NewCoin("ugnot", 5)}
	x := c.AmountOf("ugnot")
	h := &num.H{c}
	h.Bump()
	y := c.AmountOf("ugnot")
	return x, y
}
