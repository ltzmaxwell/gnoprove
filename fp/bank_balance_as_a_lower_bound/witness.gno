// PKGPATH: gno.land/r/demo/balfloor
package balfloor

import "chain/banker"

// @ use "chain/banker"

// @ invariant owns(Bank()) && (ugnot(vault) >= 1 ==> !empty)
var vault address
var empty bool

func init(cur realm) { vault = cur.Address() }

func Check(cur realm) {
	empty = banker.NewReadonlyBanker().GetCoin(vault, "ugnot") == 0
}

// @ ensures result ==> result2 == 0
func Held() (bool, int64) {
	return empty, banker.NewReadonlyBanker().GetCoin(vault, "ugnot")
}
