// PKGPATH: gno.land/r/demo/exportedcoinsreadbyahelper
package exportedcoinsreadbyahelper

import (
	"chain"
	"chain/banker"
)

// @ use "chain/banker"

type H interface{ Run() }

var Fee = chain.Coins{{"ugnot", 5}}

// @ ensures result == Fee.AmountOf("ugnot")
func fee() int64 { return Fee.AmountOf("ugnot") }

// @ requires h != nil
// @ ensures result == 0
func F(cur realm, h H) int64 {
	x := fee()
	h.Run()
	return fee() - x
}

func Bal(a address) int64 { return banker.NewReadonlyBanker().GetCoin(a, "ugnot") }
