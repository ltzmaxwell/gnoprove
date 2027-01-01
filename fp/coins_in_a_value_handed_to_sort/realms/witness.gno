// PKGPATH: gno.land/r/demo/coinsinavaluehandedtosort
package coinsinavaluehandedtosort

import (
	"chain"
	"gno.land/p/demo/num"
	"sort"
)

// @ use "chain/origsend"

// @ ensures result == result2
func B(cur realm) (int64, int64) {
	c := chain.Coins{chain.NewCoin("ugnot", 5)}
	x := c.AmountOf("ugnot")
	sort.Sort(num.Evil{c})
	y := c.AmountOf("ugnot")
	return x, y
}
